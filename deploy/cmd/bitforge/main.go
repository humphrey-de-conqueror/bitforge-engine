
package main

import (
	"context"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts"
	artrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline"
	buildrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing"
	flashinfra "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/infrastructure"
	flashrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	envinfra "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/infrastructure"
	envrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project"
	projrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets"
	secrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog"
	catrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session"
	"github.com/humphrey-de-conqueror/bitforge-engine/gateway"
	"github.com/humphrey-de-conqueror/bitforge-engine/mcp"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
	sessinfra "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/infrastructure"
)

type osProcessRunner struct{}

func (r *osProcessRunner) LookPath(_ context.Context, binary string) (string, error) {
	return exec.LookPath(binary)
}

func (r *osProcessRunner) Start(ctx context.Context, spec ports.ExecSpec) (ports.ProcessHandle, error) {
	cmd := exec.CommandContext(ctx, spec.Command, spec.Args...)

	if spec.WorkDir != "" {
		cmd.Dir = spec.WorkDir
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return &osHandle{
		cmd:    cmd,
		stdout: stdout,
		stderr: stderr,
		stdin:  stdin,
	}, nil
}

type osHandle struct {
	cmd    *exec.Cmd
	stdout io.Reader
	stderr io.Reader
	stdin  io.WriteCloser
}

func (h *osHandle) Stdout() io.Reader     { return h.stdout }
func (h *osHandle) Stderr() io.Reader     { return h.stderr }
func (h *osHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *osHandle) Wait() error           { return h.cmd.Wait() }

func (h *osHandle) KillGroup() error {
	if h.cmd.Process != nil {
		return h.cmd.Process.Kill()
	}
	return nil
}

func main() {
	stdioOnly := flag.Bool("stdio", false, "Run exclusively as an MCP stdio subprocess instead of HTTP server")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", filepath.Join(os.TempDir(), "bitforge-data"), "Local state directory")
	flag.Parse()

	bus := events.NewInMemoryBus()

	vault, err := secrepo.NewEncryptedFileVault(
		filepath.Join(*dataDir, "vault.json"),
		"bitforge-local-dev",
	)
	if err != nil {
		log.Fatalf("vault init failed: %v", err)
	}

	secSvc := secrets.NewService(vault)
	catSvc := stack_catalog.NewService(catrepo.NewBuiltinCatalog())
	osRunner := &osProcessRunner{}

	envSvc := host_environment.NewService(
		envrepo.NewInMemoryHostRepo(),
		secSvc,
		func(_ context.Context, hp envv1.HostProfile) (ports.ProcessRunner, error) {
			if hp.Kind == envv1.HostCloudSSH {
				return &envinfra.SSHProcessRunner{
					Spec:    envv1.HostConnectionSpec{HostProfile: hp},
					Secrets: secSvc,
				}, nil
			}

			return osRunner, nil
		},
		bus,
	)

	projSvc := project.NewService(
		projrepo.NewInMemoryProjectRepo(),
		catSvc,
		bus,
	)

	artRepo, err := artrepo.NewFileArtifactRepo(
		filepath.Join(*dataDir, "artifacts", "index.json"),
	)
	if err != nil {
		log.Fatalf("artifact repo init failed: %v", err)
	}

	artSvc, err := artifacts.NewService(
		artRepo,
		secSvc,
		filepath.Join(*dataDir, "artifacts"),
		bus,
	)
	if err != nil {
		log.Fatalf("artifacts init failed: %v", err)
	}

	buildSvc := build_pipeline.NewService(
		buildrepo.NewInMemoryJobRepo(),
		envSvc,
		projSvc,
		artSvc,
		func(_ context.Context, spec envv1.HostConnectionSpec) (ports.ProcessRunner, error) {
			if spec.Kind == envv1.HostCloudSSH {
				return &envinfra.SSHProcessRunner{
					Spec:    spec,
					Secrets: secSvc,
				}, nil
			}

			return osRunner, nil
		},
		bus,
	)

	sessSvc := target_session.NewService(
		artSvc,
		catSvc,
		osRunner,
		&sessinfra.BugstSerialOpener{},
		nil,
		bus,
	)

	flashSvc := flashing.NewService(
		flashrepo.NewInMemoryFlashRepo(),
		artSvc,
		secSvc,
		[]ports.FlasherDriver{
			&flashinfra.SubprocessFlasherDriver{Runner: osRunner},
		},
		bus,
	)

	mcpSrv := &mcp.Server{
		Catalog:   catSvc,
		Env:       envSvc,
		Project:   projSvc,
		Build:     buildSvc,
		Artifacts: artSvc,
		Session:   sessSvc,
		Flashing:  flashSvc,
	}

	if *stdioOnly {
		if err := mcp.RunStdioDefault(context.Background(), mcpSrv); err != nil {
			log.Fatalf("mcp stdio error: %v", err)
		}
		return
	}

	apiHandler := gateway.NewHTTPHandler(gateway.Services{
		Secrets:   secSvc,
		Env:       envSvc,
		Catalog:   catSvc,
		Project:   projSvc,
		Build:     buildSvc,
		Artifacts: artSvc,
		Session:   sessSvc,
		Flashing:  flashSvc,
		Bus:       bus,
	})

	rootMux := http.NewServeMux()

	rootMux.Handle("/api/", apiHandler)
	rootMux.Handle("/mcp", mcpSrv)

	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"bitforge-engine"}`))
	})

	// Global CORS middleware.
	corsHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		// Handle browser CORS preflight requests.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		rootMux.ServeHTTP(w, r)
	})

	log.Printf(
		"BitForge Engine listening on http://0.0.0.0%s (API: /api/v1, MCP: /mcp, Health: /healthz)",
		*addr,
	)

	if err := http.ListenAndServe(*addr, corsHandler); err != nil {
		log.Fatal(err)
	}
}
