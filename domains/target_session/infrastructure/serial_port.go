package infrastructure

import (
	"fmt"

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
		return nil, fmt.Errorf("serial device path is required (e.g. /dev/ttyUSB0 or /dev/ttyACM0)")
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

// ListPorts enumerates currently attached UART/USB serial devices without failing if none exist.
func (o *BugstSerialOpener) ListPorts() ([]string, error) {
	list, err := serial.GetPortsList()
	if err != nil {
		return nil, nil
	}
	return list, nil
}

var _ ports.SerialOpener = (*BugstSerialOpener)(nil)