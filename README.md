# BitForge Engine

A standalone execution control plane, hardware orchestrator, and MCP server for **BitForge**.

Built in Go using **Domain-Driven Design by package** (`domains/<name>/`), BitForge Engine runs completely independently on any workstation, build server, or cloud VM. Remote frontends (such as the BitForge web GUI) or AI agents connect to it by pointing at its IP/domain and port:
1. **HTTP REST & SSE Gateway (`/api/v1/*`)** for remote or local GUI clients
2. **Model Context Protocol Server (`/mcp` over HTTP JSON-RPC 2.0, or `--stdio`)** for AI agents with two-tier safety gates and audit logging
3. **Health Check (`/healthz`)** for liveness probes and frontend connection verification

---

## Bounded Contexts

| Domain | Responsibility | Key Exports (`api/v1`) |
| :--- | :--- | :--- |
| `secrets` | AES-256-GCM encrypted vault for SSH private keys, signing keys, and tokens (`secret://...`) | `StoreSecret`, `ResolveSecretRef`, `ListSecretRefs` |
| `host_environment` | Build host registry (`localhost` vs. remote SSH cloud runners) and live toolchain/container probing | `RegisterHost`, `ProbeEnvironment`, `GetHostConnectionSpec` |
| `stack_catalog` | Read-only reference catalog of target hardware boards and OS/RTOS/MCU SDK plugins | `ListBoards`, `GetBoardSpec`, `ListStackPlugins` |
| `project` | Mutable user workspace profiles, Kconfig symbol diffs, fragments, patches, DTS overlays, and snapshot synthesis | `SaveProjectProfile`, `ResolveBuildSpec` (`BuildSpecSnapshot`) |
| `build_pipeline` | Per-board serialized build queue, local/container/SSH process execution, and live log streaming | `StartBuild`, `CancelBuild`, `GetBuildJob`, `ListBuildJobs` |
| `artifacts` | Immutable firmware storage, SHA-256 digests, ECDSA signing metadata, and SPDX SBOM descriptors | `PublishArtifact`, `GetArtifact`, `ListArtifacts`, `OpenArtifactBinary` |
| `target_session` | Interactive long-lived sessions (`QEMU` PTY, physical `UART` serial, `GDB/SWD`) addressed by `session_id` | `StartSession`, `StopSession`, `WriteSessionInput`, `ToggleBreakpoint` |
| `flashing` | Serialized one-shot hardware flashing jobs (`rpi-ssh`, `stlink`, `jlink`, `esptool`, `dfu-util`, `fastboot`, `dd`) | `StartFlashJob`, `GetFlashJob`, `ListFlashJobs` |

---

## Quick Start

### 1. Run Architecture Boundary & Domain Contract Tests
```bash
go test -v ./...
```

### 2. Start the Standalone Engine (HTTP API + HTTP MCP)
```bash
go run ./deploy/cmd/bitforge --addr=:8080
```
* **Health Check:** `GET http://<host>:8080/healthz`
* **REST API:** `http://<host>:8080/api/v1/`
* **Live Event Stream (SSE):** `GET http://<host>:8080/api/v1/events/stream`
* **MCP JSON-RPC Endpoint:** `POST http://<host>:8080/mcp`

### 3. Run in Dedicated MCP Stdio Mode (Optional Subprocess Mode)
```bash
go run ./deploy/cmd/bitforge --stdio
```

---

## Architectural Guardrails

* **API-Only Cross-Domain Imports:** Domains may only import another domain's `api/v1` package and only if declared in `metadata.json`. Enforced automatically by `tests/architecture_test.go`.
* **Two-Tier MCP Safety:** Read-only tools (`list_boards`, `list_plugins`, `probe_environment`, `list_artifacts`) execute immediately; mutating tools (`start_build`, `flash_artifact`) require explicit `"confirm": true` and append every call to an audit trail.
* **Per-Board Concurrency Serialization:** Builds and hardware flashes acquire a per-board execution slot (`concurrency = 1` per `board_id`) to prevent workspace corruption or USB/UART contention.

---

## Project Structure

```text
bitforge-engine/
├── go.mod
├── README.md
├── deploy/
│   └── cmd/
│       └── bitforge/
│           └── main.go                  # Composition root wiring all 8 domains, HTTP gateway & MCP
├── domains/
│   ├── secrets/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/secrets.go
│   │   ├── entities/secret.go
│   │   ├── repositories/vault_repo.go
│   │   └── tests/contract_test.go
│   ├── host_environment/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/environment.go
│   │   ├── infrastructure/prober.go
│   │   ├── repositories/host_repo.go
│   │   └── tests/contract_test.go
│   ├── stack_catalog/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/catalog.go
│   │   ├── repositories/static_catalog.go
│   │   └── tests/contract_test.go
│   ├── project/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/project.go
│   │   ├── entities/synthesizer.go
│   │   ├── repositories/project_repo.go
│   │   └── tests/contract_test.go
│   ├── build_pipeline/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/pipeline.go
│   │   ├── repositories/job_repo.go
│   │   └── tests/contract_test.go
│   ├── artifacts/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/artifacts.go
│   │   ├── repositories/artifact_repo.go
│   │   └── tests/contract_test.go
│   ├── target_session/
│   │   ├── metadata.json
│   │   ├── service.go
│   │   ├── api/v1/session.go
│   │   └── tests/contract_test.go
│   └── flashing/
│       ├── metadata.json
│       ├── service.go
│       ├── api/v1/flashing.go
│       ├── repositories/flash_repo.go
│       └── tests/contract_test.go
├── gateway/
│   └── http_server.go                   # Thin REST + SSE HTTP adapter over domain api/v1 interfaces
├── mcp/
│   └── server.go                        # Two-tier MCP JSON-RPC 2.0 adapter (HTTP /mcp & stdio)
├── shared/
│   ├── events/
│   │   ├── bus.go                       # EventBus pub/sub interface & DomainEvent envelope
│   │   └── inmemory.go                  # Thread-safe in-memory EventBus implementation
│   └── ports/
│       ├── hardware.go                  # ProcessRunner, SerialOpener, FlasherDriver & DebugProbe ports
│       └── fakes.go                     # Deterministic offline fakes for unit & contract tests
└── tests/
    └── architecture_test.go             # AST import boundary & metadata.json dependency validator
```