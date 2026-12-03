
package v1

import (
	"context"
	"time"
)

type SessionKind string

const (
	SessionQEMU   SessionKind = "qemu"
	SessionSerial SessionKind = "serial"
	SessionGDB    SessionKind = "gdb"
)

// TargetConnection describes the physically attached board or local emulator,
// distinct from the build host.
type TargetConnection struct {
	Kind       SessionKind `json:"kind"`
	BoardID    string      `json:"board_id"`
	ArtifactID string      `json:"artifact_id,omitempty"`
	SerialPort string      `json:"serial_port,omitempty"`
	BaudRate   int         `json:"baud_rate,omitempty"`
	GDBPort    int         `json:"gdb_port,omitempty"`
}

type SessionInfo struct {
	ID          string           `json:"id"`
	Connection  TargetConnection `json:"connection"`
	Active      bool             `json:"active"`
	Breakpoints []string         `json:"breakpoints,omitempty"`
	StartedAt   time.Time        `json:"started_at"`
}

type Service interface {
	StartSession(ctx context.Context, conn TargetConnection) (SessionInfo, error)
	StopSession(ctx context.Context, sessionID string) error
	WriteSessionInput(ctx context.Context, sessionID string, data []byte) error
	ToggleBreakpoint(ctx context.Context, sessionID string, location string) (SessionInfo, error)
	GetSession(ctx context.Context, sessionID string) (SessionInfo, error)
	ListActiveSessions(ctx context.Context) ([]SessionInfo, error)
	ListSerialPorts(ctx context.Context) ([]string, error)
}
