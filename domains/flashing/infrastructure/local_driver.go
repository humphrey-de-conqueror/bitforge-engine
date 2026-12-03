package infrastructure

import (
	"context"
	"fmt"

	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

// SubprocessFlasherDriver wraps local bare-metal flashing CLI tools via ProcessRunner.
type SubprocessFlasherDriver struct {
	Runner ports.ProcessRunner
}

func (d *SubprocessFlasherDriver) Supports(transport string) bool {
	switch transport {
	case "rpi-ssh", "stlink", "jlink", "esptool", "dfu-util", "fastboot", "dd":
		return true
	default:
		return false
	}
}

func (d *SubprocessFlasherDriver) Flash(ctx context.Context, req ports.FlashRequest, onProgress func(int, string)) error {
	onProgress(15, fmt.Sprintf("Preparing %s transport for %s", req.Transport, req.TargetURI))

	var cmd string
	var args []string
	offset := req.OffsetHex
	if offset == "" {
		offset = "0x08000000"
	}

	switch req.Transport {
	case "rpi-ssh":
		cmd = "scp"
		args = []string{req.ImagePath, req.TargetURI + ":/boot/firmware/kernel8.img"}
	case "stlink":
		cmd = "st-flash"
		args = []string{"--reset", "write", req.ImagePath, offset}
	case "esptool":
		cmd = "esptool.py"
		args = []string{"--port", req.TargetURI, "write_flash", "0x0", req.ImagePath}
	case "dfu-util":
		cmd = "dfu-util"
		args = []string{"-a", "0", "-D", req.ImagePath}
	case "fastboot":
		cmd = "fastboot"
		args = []string{"flash", "boot", req.ImagePath}
	case "dd":
		cmd = "dd"
		args = []string{"if=" + req.ImagePath, "of=" + req.TargetURI, "bs=4M", "status=progress"}
	default:
		return fmt.Errorf("unsupported flash transport %q", req.Transport)
	}

	onProgress(45, fmt.Sprintf("Executing: %s %v", cmd, args))
	handle, err := d.Runner.Start(ctx, ports.ExecSpec{Command: cmd, Args: args})
	if err != nil {
		return err
	}
	if err := handle.Wait(); err != nil {
		return err
	}

	onProgress(100, "Hardware flash completed")
	return nil
}