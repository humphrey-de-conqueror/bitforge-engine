package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
	"net/http"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	buildv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	flashv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	sessionv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/api/v1"
)

type ToolTier string

const (
	TierReadOnly ToolTier = "read_only"
	TierMutating ToolTier = "mutating"
)

type ToolDescriptor struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tier        ToolTier `json:"tier"`
}

type AuditRecord struct {
	Timestamp string   `json:"timestamp"`
	Tool      string   `json:"tool"`
	Tier      ToolTier `json:"tier"`
	Args      any      `json:"args"`
	Allowed   bool     `json:"allowed"`
	Outcome   string   `json:"outcome"`
}

// Server exposes BitForge domain APIs over MCP JSON-RPC (stdio) with safety tiers and audit logging (§17).
type Server struct {
	Catalog   catalogv1.Service
	Env       envv1.Service
	Project   projectv1.Service
	Build     buildv1.Service
	Artifacts artifactsv1.Service
	Session   sessionv1.Service
	Flashing  flashv1.Service

	mu       sync.Mutex
	auditLog []AuditRecord
}

func (s *Server) Tools() []ToolDescriptor {
	return []ToolDescriptor{
		{Name: "list_boards", Description: "List supported embedded boards and architectures", Tier: TierReadOnly},
		{Name: "list_plugins", Description: "List OS, RTOS, and MCU SDK plugins", Tier: TierReadOnly},
		{Name: "probe_environment", Description: "Probe local or remote SSH host toolchains", Tier: TierReadOnly},
		{Name: "list_artifacts", Description: "List compiled firmware artifacts and digests", Tier: TierReadOnly},
		{Name: "start_build", Description: "Queue a firmware build (requires confirm: true)", Tier: TierMutating},
		{Name: "flash_artifact", Description: "Flash firmware to attached hardware (requires confirm: true)", Tier: TierMutating},
	}
}

func (s *Server) recordAudit(tool string, tier ToolTier, args any, allowed bool, outcome string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditLog = append(s.auditLog, AuditRecord{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Tool:      tool,
		Tier:      tier,
		Args:      args,
		Allowed:   allowed,
		Outcome:   outcome,
	})
}

func (s *Server) AuditTrail() []AuditRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AuditRecord(nil), s.auditLog...)
}

func (s *Server) InvokeTool(ctx context.Context, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "list_boards":
		res, err := s.Catalog.ListBoards(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "list_plugins":
		res, err := s.Catalog.ListStackPlugins(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "probe_environment":
		var p struct {
			HostID string `json:"host_id"`
		}
		_ = json.Unmarshal(rawArgs, &p)
		if p.HostID == "" {
			p.HostID = "localhost"
		}
		res, err := s.Env.ProbeEnvironment(ctx, p.HostID)
		s.recordAudit(name, TierReadOnly, p, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "list_artifacts":
		res, err := s.Artifacts.ListArtifacts(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "start_build":
		var p struct {
			ProjectID string `json:"project_id"`
			HostID    string `json:"host_id"`
			Confirm   bool   `json:"confirm"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, p, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: start_build requires explicit confirm: true")
		}
		res, err := s.Build.StartBuild(ctx, buildv1.StartBuildCmd{ProjectID: p.ProjectID, HostID: p.HostID})
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("job=%s err=%v", res.ID, err))
		return res, err

	case "flash_artifact":
		var p struct {
			flashv1.StartFlashCmd
			Confirm bool `json:"confirm"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, p, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: flash_artifact requires explicit confirm: true")
		}
		res, err := s.Flashing.StartFlashJob(ctx, p.StartFlashCmd)
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("flash=%s err=%v", res.ID, err))
		return res, err

	default:
		return nil, fmt.Errorf("unknown MCP tool %q", name)
	}
}

// ServeStdio speaks line-delimited JSON-RPC 2.0 over stdin/stdout for local AI agents (§17.4.5).
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2024-11-05",
					"serverInfo":      map[string]string{"name": "bitforge-mcp", "version": "1.0.0"},
					"capabilities":    map[string]any{"tools": map[string]any{}},
				},
			})
		case "tools/list":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"tools": s.Tools()},
			})
		case "tools/call":
			var call struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &call)
			res, err := s.InvokeTool(ctx, call.Name, call.Arguments)
			if err != nil {
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": err.Error()}}},
				})
				continue
			}
			rawRes, _ := json.MarshalIndent(res, "", "  ")
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"content": []map[string]string{{"type": "text", "text": string(rawRes)}}},
			})
		}
	}
	return scanner.Err()
}

func RunStdioDefault(ctx context.Context, srv *Server) error {
	return srv.ServeStdio(ctx, os.Stdin, os.Stdout)
}

// ServeHTTP exposes MCP JSON-RPC 2.0 over HTTP (POST /mcp) alongside the GUI gateway.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)

	switch req.Method {
	case "initialize":
		_ = enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]string{"name": "bitforge-mcp", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		})
	case "tools/list":
		_ = enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{"tools": s.Tools()},
		})
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &call)
		res, err := s.InvokeTool(r.Context(), call.Name, call.Arguments)
		if err != nil {
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": err.Error()}}},
			})
			return
		}
		rawRes, _ := json.MarshalIndent(res, "", "  ")
		_ = enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{"content": []map[string]string{{"type": "text", "text": string(rawRes)}}},
		})
	default:
		_ = enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "method not found: " + req.Method},
		})
	}
}