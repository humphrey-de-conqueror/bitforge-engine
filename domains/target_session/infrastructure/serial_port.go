package infrastructure

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
	"go.bug.st/serial"
)

// BugstSerialOpener opens physical UART/USB-TTL serial ports via go.bug.st/serial.
type BugstSerialOpener struct{}

type bugstPortWrapper struct {
	serial.Port
	mode *serial.Mode
}

func (w *bugstPortWrapper) SetBaudRate(baud int) error {
	w.mode.BaudRate = baud
	return w.Port.SetMode(w.mode)
}

func (o *BugstSerialOpener) Open(cfg ports.SerialConfig) (ports.SerialPort, error) {
	if cfg.Port == "" {
		return nil, fmt.Errorf("serial device path is required (e.g. /dev/ttyUSB0, /dev/ttyACM0, or /dev/serial/by-id/...)")
	}
	baud := cfg.BaudRate
	if baud <= 0 {
		baud = 115200
	}
	dataBits := cfg.DataBits
	if dataBits <= 0 {
		dataBits = 8
	}
	stopBits := serial.OneStopBit
	if cfg.StopBits == 2 {
		stopBits = serial.TwoStopBits
	}
	parity := serial.NoParity
	switch cfg.Parity {
	case "odd", "O":
		parity = serial.OddParity
	case "even", "E":
		parity = serial.EvenParity
	}

	mode := &serial.Mode{
		BaudRate: baud,
		DataBits: dataBits,
		Parity:   parity,
		StopBits: stopBits,
	}
	port, err := serial.Open(cfg.Port, mode)
	if err != nil {
		return nil, fmt.Errorf("serial device %s unavailable: %w", cfg.Port, err)
	}
	return &bugstPortWrapper{Port: port, mode: mode}, nil
}

// ListPorts enumerates attached UART/USB serial buses, hardware UARTs, and /dev/serial/by-id symlinks.
func (o *BugstSerialOpener) ListPorts() ([]string, error) {
	seen := make(map[string]struct{})
	add := func(p string) {
		if p == "" {
			return
		}
		if _, err := os.Stat(p); err == nil {
			seen[p] = struct{}{}
		}
	}

	if detected, err := serial.GetPortsList(); err == nil {
		for _, p := range detected {
			add(p)
		}
	}

	patterns := []string{
		"/dev/serial/by-id/*",
		"/dev/ttyUSB*",
		"/dev/ttyACM*",
		"/dev/ttyAMA*",
		"/dev/ttyS[0-3]",
		"/dev/cu.usb*",
		"/dev/cu.SLAB*",
	}
	for _, pat := range patterns {
		if matches, err := filepath.Glob(pat); err == nil {
			for _, m := range matches {
				add(m)
			}
		}
	}

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

var _ ports.SerialOpener = (*BugstSerialOpener)(nil)