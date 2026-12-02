package ports

import (
	"context"
	"io"
)

// ExecSpec describes a command executed locally, in a container, or over SSH.
type ExecSpec struct {
	Command     string
	Args        []string
	WorkDir     string
	Env         map[string]string
	UsePTY      bool
	ContainerID string // Optional Docker/Podman image/container
}

// ProcessHandle represents a running OS process or PTY session.
type ProcessHandle interface {
	Stdout() io.Reader
	Stderr() io.Reader
	Stdin() io.WriteCloser
	Wait() error
	KillGroup() error
}

// ProcessRunner abstracts local exec, container exec, and remote SSH exec.
type ProcessRunner interface {
	Start(ctx context.Context, spec ExecSpec) (ProcessHandle, error)
	LookPath(ctx context.Context, binary string) (string, error)
}

// SerialConfig defines physical UART parameters.
type SerialConfig struct {
	Port     string
	BaudRate int
	DataBits int
	StopBits int
	Parity   string
}

// SerialPort abstracts go.bug.st/serial for deterministic testing without hardware.
type SerialPort interface {
	io.ReadWriteCloser
	SetBaudRate(baud int) error
}

type SerialOpener interface {
	Open(cfg SerialConfig) (SerialPort, error)
	ListPorts() ([]string, error)
}

// FlashRequest holds parameters for a hardware programmer driver.
type FlashRequest struct {
	Transport  string // "rpi-ssh", "stlink", "jlink", "esptool", "dfu-util", "fastboot", "dd"
	TargetURI  string // e.g. "pi@192.168.1.142", "/dev/ttyUSB0", "/dev/sdb"
	ImagePath  string
	OffsetHex  string
	Verify     bool
}

// FlasherDriver abstracts hardware flashing protocols.
type FlasherDriver interface {
	Supports(transport string) bool
	Flash(ctx context.Context, req FlashRequest, onProgress func(pct int, msg string)) error
}

// DebugProbe abstracts GDB / OpenOCD / J-Link SWD sessions.
type DebugProbe interface {
	StartServer(ctx context.Context, boardID string, port int) (ProcessHandle, error)
}