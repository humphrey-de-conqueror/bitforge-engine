package infrastructure

import (
	"fmt"
	"io"

	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
	"go.bug.st/serial"
)

// BugstSerialOpener opens physical UART/USB-TTL serial ports via go.bug.st/serial.
type BugstSerialOpener struct{}

func (o *BugstSerialOpener) Open(device string, baud int) (io.ReadWriteCloser, error) {
	if device == "" {
		return nil, fmt.Errorf("serial device path is required (e.g. /dev/ttyUSB0 or /dev/ttyACM0)")
	}
	if baud <= 0 {
		baud = 115200
	}
	port, err := serial.Open(device, &serial.Mode{
		BaudRate: baud,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	})
	if err != nil {
		return nil, fmt.Errorf("serial device %s unavailable: %w", device, err)
	}
	return port, nil
}

// ListDetectedPorts enumerates currently attached UART/USB serial devices without failing if none exist.
func ListDetectedPorts() []string {
	list, err := serial.GetPortsList()
	if err != nil {
		return nil
	}
	return list
}

var _ ports.SerialOpener = (*BugstSerialOpener)(nil)