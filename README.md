```
backend/
├── go.mod
├── shared/
│   ├── events/
│   │   └── bus.go    # EventBus interface + DomainEvent envelope
│   └── ports/
│       └── hardware.go    # ProcessRunner, SerialPort, FlasherDriver, DebugProbe interfaces
├── domains/
│   ├── secrets/
│   │   ├── metadata.json
│   │   ├── api/v1/secrets.go
│   │   └── tests/contract_test.go
│   ├── host_environment/
│   │   ├── metadata.json
│   │   ├── api/v1/environment.go
│   │   └── tests/contract_test.go
│   ├── stack_catalog/
│   │   ├── metadata.json
│   │   ├── api/v1/catalog.go
│   │   └── tests/contract_test.go
│   ├── project/
│   │   ├── metadata.json
│   │   ├── api/v1/project.go
│   │   └── tests/contract_test.go
│   ├── build_pipeline/
│   │   ├── metadata.json
│   │   ├── api/v1/pipeline.go
│   │   └── tests/contract_test.go
│   ├── artifacts/
│   │   ├── metadata.json
│   │   ├── api/v1/artifacts.go
│   │   └── tests/contract_test.go
│   ├── target_session/
│   │   ├── metadata.json
│   │   ├── api/v1/session.go
│   │   └── tests/contract_test.go
│   └── flashing/
│       ├── metadata.json
│       ├── api/v1/flashing.go
│       └── tests/contract_test.go
└── tests/
    └── architecture_test.go         # Global boundary & metadata dependency validator (§2 & §11)
```