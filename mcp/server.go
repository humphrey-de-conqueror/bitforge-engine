package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	buildv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	flashv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	sessionv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/api/v1"
)

type ToolTier string

const (
	TierReadOnly ToolTier = "read_only"
	TierMutating ToolTier = "mutating"
)

type ToolDescriptor struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Tier        ToolTier       `json:"tier"`
	InputSchema map[string]any `json:"inputSchema"`
}

type AuditRecord struct {
	Timestamp string   `json:"timestamp"`
	Tool      string   `json:"tool"`
	Tier      ToolTier `json:"tier"`
	Args      any      `json:"args"`
	Allowed   bool     `json:"allowed"`
	Outcome   string   `json:"outcome"`
}

// Server exposes all BitForge domain APIs over MCP JSON-RPC (stdio & HTTP) with safety tiers and audit logging.
type Server struct {
	Secrets   secretsv1.Service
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
		// Catalog & Environment
		{
			Name:        "list_boards",
			Description: "List supported embedded boards, architectures, flash/RAM specs, and QEMU commands",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_plugins",
			Description: "List OS, RTOS, and MCU SDK plugins (Linux, Zephyr, ESP-IDF, etc.)",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_hosts",
			Description: "List configured local and remote SSH build hosts",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "register_host",
			Description: "Register a remote cloud/SSH build host (requires confirm: true)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":            map[string]any{"type": "string"},
					"kind":            map[string]any{"type": "string", "enum": []string{"localhost", "cloud_ssh"}},
					"address":         map[string]any{"type": "string"},
					"ssh_port":        map[string]any{"type": "integer"},
					"ssh_user":        map[string]any{"type": "string"},
					"ssh_key_ref":     map[string]any{"type": "string"},
					"container_image": map[string]any{"type": "string"},
					"confirm":         map[string]any{"type": "boolean"},
				},
				"required": []string{"name", "kind", "address", "confirm"},
			},
		},
		{
			Name:        "probe_environment",
			Description: "Probe local or remote SSH host toolchains (cross-compilers, QEMU, esptool, openocd, Docker)",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host_id": map[string]any{"type": "string", "default": "localhost"},
				},
			},
		},

		// Secrets Vault
		{
			Name:        "list_secrets",
			Description: "List stored secret reference metadata (never exposes secret values)",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "store_secret",
			Description: "Store an encrypted SSH private key, signing key, or API token in the vault (requires confirm: true)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ref":     map[string]any{"type": "string", "description": "e.g. secret://ssh/build-host"},
					"kind":    map[string]any{"type": "string", "enum": []string{"ssh_private_key", "signing_key", "api_token"}},
					"label":   map[string]any{"type": "string"},
					"value":   map[string]any{"type": "string"},
					"confirm": map[string]any{"type": "boolean"},
				},
				"required": []string{"ref", "kind", "value", "confirm"},
			},
		},
		{
			Name:        "delete_secret",
			Description: "Delete a secret reference from the encrypted vault (requires confirm: true)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ref":     map[string]any{"type": "string"},
					"confirm": map[string]any{"type": "boolean"},
				},
				"required": []string{"ref", "confirm"},
			},
		},

		// Projects & Config Synthesis
		{
			Name:        "list_projects",
			Description: "List saved embedded project profiles",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "save_project",
			Description: "Create or update a project profile including board, stack, local source tree URI, Kconfig overrides, and DTS overlay",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":                  map[string]any{"type": "string"},
					"name":                map[string]any{"type": "string"},
					"board_id":            map[string]any{"type": "string"},
					"stack_plugin_id":     map[string]any{"type": "string"},
					"stack_version":       map[string]any{"type": "string"},
					"source_uri":          map[string]any{"type": "string", "description": "Local path (e.g. /opt/linux) or remote URI"},
					"source_ref":          map[string]any{"type": "string"},
					"kconfig_overrides":   map[string]any{"type": "array"},
					"out_of_tree_modules": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"dts_overlay_content": map[string]any{"type": "string"},
					"bootloader":          map[string]any{"type": "string"},
					"kernel_cmdline":      map[string]any{"type": "string"},
					"secure_boot_enabled": map[string]any{"type": "boolean"},
					"signing_key_ref":     map[string]any{"type": "string"},
				},
				"required": []string{"board_id", "stack_plugin_id"},
			},
		},
		{
			Name:        "resolve_build_spec",
			Description: "Synthesize and preview the immutable BuildSpecSnapshot (.config/prj.conf + DTS) for a project without building",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string"},
				},
				"required": []string{"project_id"},
			},
		},

		// Build Pipeline & Artifacts
		{
			Name:        "start_build",
			Description: "Queue and run a firmware build on a target host (requires confirm: true)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string"},
					"host_id":    map[string]any{"type": "string", "default": "localhost"},
					"confirm":    map[string]any{"type": "boolean"},
				},
				"required": []string{"project_id", "confirm"},
			},
		},
		{
			Name:        "get_build",
			Description: "Get current status, stage, summary, or error message for a build job",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"build_id": map[string]any{"type": "string"},
				},
				"required": []string{"build_id"},
			},
		},
		{
			Name:        "list_artifacts",
			Description: "List compiled firmware artifacts, storage paths, sizes, signing status, and SHA-256 digests",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},

		// Target Sessions (Serial UART, QEMU, OpenOCD GDB) & Flashing
		{
			Name:        "list_serial_ports",
			Description: "Scan and list locally attached UART/USB-TTL serial ports (/dev/ttyUSB*, /dev/ttyACM*, /dev/serial/by-id/*)",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_sessions",
			Description: "List currently active QEMU, hardware UART serial, or OpenOCD GDB sessions",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "start_session",
			Description: "Start a target console or debug session (kind: 'serial', 'qemu', or 'gdb')",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":        map[string]any{"type": "string", "enum": []string{"serial", "qemu", "gdb"}},
					"board_id":    map[string]any{"type": "string"},
					"artifact_id": map[string]any{"type": "string"},
					"serial_port": map[string]any{"type": "string"},
					"baud_rate":   map[string]any{"type": "integer", "default": 115200},
					"gdb_port":    map[string]any{"type": "integer", "default": 3333},
				},
				"required": []string{"kind", "board_id"},
			},
		},
		{
			Name:        "send_session_input",
			Description: "Write bytes/commands to an active QEMU or hardware UART serial session",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"session_id": map[string]any{"type": "string"},
					"data":       map[string]any{"type": "string"},
				},
				"required": []string{"session_id", "data"},
			},
		},
		{
			Name:        "stop_session",
			Description: "Close and release an active QEMU, UART serial, or OpenOCD GDB session (frees /dev/ttyUSB* before flashing)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"session_id": map[string]any{"type": "string"},
				},
				"required": []string{"session_id"},
			},
		},
		{
			Name:        "flash_artifact",
			Description: "Flash a compiled firmware artifact to physical hardware (requires confirm: true)",
			Tier:        TierMutating,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"artifact_id": map[string]any{"type": "string"},
					"board_id":    map[string]any{"type": "string"},
					"transport":   map[string]any{"type": "string", "enum": []string{"esptool", "stlink", "jlink", "dfu-util", "fastboot", "rpi-ssh", "dd"}},
					"target_uri":  map[string]any{"type": "string"},
					"offset_hex":  map[string]any{"type": "string"},
					"verify":      map[string]any{"type": "boolean", "default": true},
					"confirm":     map[string]any{"type": "boolean"},
				},
				"required": []string{"artifact_id", "board_id", "transport", "target_uri", "confirm"},
			},
		},
		{
			Name:        "get_audit_trail",
			Description: "Inspect the MCP server's security and tool invocation audit log",
			Tier:        TierReadOnly,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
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

	case "list_hosts":
		res, err := s.Env.ListHosts(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "register_host":
		var p struct {
			envv1.RegisterHostCmd
			Confirm bool `json:"confirm"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, p.RegisterHostCmd, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: register_host requires explicit confirm: true")
		}
		res, err := s.Env.RegisterHost(ctx, p.RegisterHostCmd)
		s.recordAudit(name, TierMutating, p.RegisterHostCmd, true, fmt.Sprintf("host=%s err=%v", res.ID, err))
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

	case "list_secrets":
		if s.Secrets == nil {
			return nil, errors.New("secrets service not configured")
		}
		res, err := s.Secrets.ListSecretRefs(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "store_secret":
		if s.Secrets == nil {
			return nil, errors.New("secrets service not configured")
		}
		var p struct {
			Ref     secretsv1.SecretRef  `json:"ref"`
			Kind    secretsv1.SecretKind `json:"kind"`
			Label   string               `json:"label"`
			Value   string               `json:"value"`
			Confirm bool                 `json:"confirm"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		redactedArgs := map[string]any{"ref": p.Ref, "kind": p.Kind, "label": p.Label, "value": "[REDACTED]"}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, redactedArgs, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: store_secret requires explicit confirm: true")
		}
		res, err := s.Secrets.StoreSecret(ctx, secretsv1.StoreSecretCmd{
			Ref:   p.Ref,
			Kind:  p.Kind,
			Label: p.Label,
			Value: []byte(p.Value),
		})
		s.recordAudit(name, TierMutating, redactedArgs, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "delete_secret":
		if s.Secrets == nil {
			return nil, errors.New("secrets service not configured")
		}
		var p struct {
			Ref     secretsv1.SecretRef `json:"ref"`
			Confirm bool                `json:"confirm"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, p, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: delete_secret requires explicit confirm: true")
		}
		err := s.Secrets.DeleteSecret(ctx, p.Ref)
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("err=%v", err))
		return map[string]bool{"deleted": err == nil}, err

	case "list_projects":
		res, err := s.Project.ListProjectProfiles(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "save_project":
		var p struct {
			projectv1.ProjectProfile
			SourceURI string `json:"source_uri"`
			SourceRef string `json:"source_ref"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		if p.SourceURI != "" {
			p.ProjectProfile.Source.URI = p.SourceURI
		}
		if p.SourceRef != "" {
			p.ProjectProfile.Source.Ref = p.SourceRef
		}
		res, err := s.Project.SaveProjectProfile(ctx, p.ProjectProfile)
		s.recordAudit(name, TierMutating, p.ProjectProfile, true, fmt.Sprintf("project=%s err=%v", res.ID, err))
		return res, err

	case "resolve_build_spec":
		var p struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		res, err := s.Project.ResolveBuildSpec(ctx, p.ProjectID)
		s.recordAudit(name, TierReadOnly, p, true, fmt.Sprintf("snapshot=%s err=%v", res.SnapshotID, err))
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
		if p.HostID == "" {
			p.HostID = "localhost"
		}
		if !p.Confirm {
			s.recordAudit(name, TierMutating, p, false, "rejected: missing confirm=true")
			return nil, errors.New("safety gate: start_build requires explicit confirm: true")
		}
		res, err := s.Build.StartBuild(ctx, buildv1.StartBuildCmd{ProjectID: p.ProjectID, HostID: p.HostID})
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("job=%s err=%v", res.ID, err))
		return res, err

	case "get_build":
		var p struct {
			BuildID string `json:"build_id"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		res, err := s.Build.GetBuildJob(ctx, p.BuildID)
		s.recordAudit(name, TierReadOnly, p, true, fmt.Sprintf("status=%s err=%v", res.Status, err))
		return res, err

	case "list_artifacts":
		res, err := s.Artifacts.ListArtifacts(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("err=%v", err))
		return res, err

	case "list_serial_ports":
		res, err := s.Session.ListSerialPorts(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("count=%d err=%v", len(res), err))
		return res, err

	case "list_sessions":
		res, err := s.Session.ListActiveSessions(ctx)
		s.recordAudit(name, TierReadOnly, nil, true, fmt.Sprintf("count=%d err=%v", len(res), err))
		return res, err

	case "start_session":
		var conn sessionv1.TargetConnection
		if err := json.Unmarshal(rawArgs, &conn); err != nil {
			return nil, err
		}
		res, err := s.Session.StartSession(ctx, conn)
		s.recordAudit(name, TierMutating, conn, true, fmt.Sprintf("session=%s err=%v", res.ID, err))
		return res, err

	case "send_session_input":
		var p struct {
			SessionID string `json:"session_id"`
			Data      string `json:"data"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		err := s.Session.WriteSessionInput(ctx, p.SessionID, []byte(p.Data))
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("err=%v", err))
		return map[string]bool{"ok": err == nil}, err

	case "stop_session":
		var p struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(rawArgs, &p); err != nil {
			return nil, err
		}
		err := s.Session.StopSession(ctx, p.SessionID)
		s.recordAudit(name, TierMutating, p, true, fmt.Sprintf("err=%v", err))
		return map[string]bool{"stopped": err == nil}, err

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

	case "get_audit_trail":
		return s.AuditTrail(), nil

	default:
		return nil, fmt.Errorf("unknown MCP tool %q", name)
	}
}

// ServeStdio speaks line-delimited JSON-RPC 2.0 over stdin/stdout for local AI agents.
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
					"serverInfo":      map[string]string{"name": "bitforge-mcp", "version": "1.1.0"},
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
				"serverInfo":      map[string]string{"name": "bitforge-mcp", "version": "1.1.0"},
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