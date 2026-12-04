package infrastructure

import (
	"context"
	"fmt"
	"strings"

	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

// OpenOCDDebugProbe launches an OpenOCD GDB/Tcl server for JTAG/SWD hardware debugging.
type OpenOCDDebugProbe struct {
	Runner ports.ProcessRunner
}

func (p *OpenOCDDebugProbe) StartServer(ctx context.Context, boardID string, gdbPort int) (ports.ProcessHandle, error) {
	if p.Runner == nil {
		return nil, fmt.Errorf("process runner not configured for debug probe")
	}
	if _, err := p.Runner.LookPath(ctx, "openocd"); err != nil {
		return nil, fmt.Errorf("openocd is not installed or not in PATH: %w", err)
	}
	if gdbPort <= 0 {
		gdbPort = 3333
	}

	args := append(
		boardOpenOCDArgs(boardID),
		"-c", fmt.Sprintf("gdb_port %d", gdbPort),
	)

	handle, err := p.Runner.Start(ctx, ports.ExecSpec{
		Command: "openocd",
		Args:    args,
	})
	if err != nil {
		return nil, fmt.Errorf("failed starting openocd for %s: %w", boardID, err)
	}
	return handle, nil
}

func boardOpenOCDArgs(boardID string) []string {
	id := strings.ToLower(strings.TrimSpace(boardID))
	switch {
	case strings.Contains(id, "stm32f4"):
		return []string{"-f", "interface/stlink.cfg", "-f", "target/stm32f4x.cfg"}
	case strings.Contains(id, "stm32f1"):
		return []string{"-f", "interface/stlink.cfg", "-f", "target/stm32f1x.cfg"}
	case strings.Contains(id, "stm32h7"):
		return []string{"-f", "interface/stlink.cfg", "-f", "target/stm32h7x.cfg"}
	case strings.Contains(id, "esp32s3"):
		return []string{"-f", "board/esp32s3-builtin.cfg"}
	case strings.Contains(id, "esp32"):
		return []string{"-f", "board/esp32-wrover-kit-3.3v.cfg"}
	case strings.Contains(id, "rp2040"), strings.Contains(id, "pico"):
		return []string{"-f", "interface/cmsis-dap.cfg", "-f", "target/rp2040.cfg"}
	case strings.Contains(id, "nrf52"):
		return []string{"-f", "interface/jlink.cfg", "-f", "target/nrf52.cfg"}
	default:
		// If boardID points to a custom .cfg file or fallback target
		if strings.HasSuffix(id, ".cfg") {
			return []string{"-f", boardID}
		}
		return []string{"-f", "interface/stlink.cfg", "-f", "target/" + id + ".cfg"}
	}
}

var _ ports.DebugProbe = (*OpenOCDDebugProbe)(nil)