
package target_session

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type activeHandle struct {
	info   v1.SessionInfo
	stdin  io.WriteCloser
	closer func() error
}

type ServiceImpl struct {
	artifactsSvc artifactsv1.Service
	catalogSvc   catalogv1.Service
	procRunner   ports.ProcessRunner
	serialOpener ports.SerialOpener
	debugProbe   ports.DebugProbe
	bus          events.Publisher

	mu       sync.RWMutex
	sessions map[string]*activeHandle
}

func NewService(
	artifactsSvc artifactsv1.Service,
	catalogSvc catalogv1.Service,
	procRunner ports.ProcessRunner,
	serialOpener ports.SerialOpener,
	debugProbe ports.DebugProbe,
	bus events.Publisher,
) v1.Service {
	return &ServiceImpl{
		artifactsSvc: artifactsSvc,
		catalogSvc:   catalogSvc,
		procRunner:   procRunner,
		serialOpener: serialOpener,
		debugProbe:   debugProbe,
		bus:          bus,
		sessions:     make(map[string]*activeHandle),
	}
}

func (s *ServiceImpl) StartSession(ctx context.Context, conn v1.TargetConnection) (v1.SessionInfo, error) {
	sessionID := fmt.Sprintf("sess-%d", time.Now().UnixNano())

	info := v1.SessionInfo{
		ID:         sessionID,
		Connection: conn,
		Active:     true,
		StartedAt:  time.Now().UTC(),
	}

	switch conn.Kind {
	case v1.SessionQEMU:
		board, err := s.catalogSvc.GetBoardSpec(ctx, conn.BoardID)
		if err != nil {
			return v1.SessionInfo{}, err
		}

		cmdParts := strings.Fields(board.QemuCommand)

		bin := "qemu-system-aarch64"
		if len(cmdParts) > 0 {
			bin = cmdParts[0]
		}

		if _, err := s.procRunner.LookPath(ctx, bin); err != nil {
			return v1.SessionInfo{}, fmt.Errorf(
				"QEMU emulator %q is not installed or not in PATH: %w",
				bin,
				err,
			)
		}

		var args []string
		if len(cmdParts) > 0 {
			args = append(args, cmdParts[1:]...)
		}

		args = append(args, "-nographic")

		if conn.ArtifactID != "" {
			art, err := s.artifactsSvc.GetArtifact(ctx, conn.ArtifactID)
			if err != nil {
				return v1.SessionInfo{}, err
			}

			args = append(args, "-kernel", art.StoragePath)
		}

		handle, err := s.procRunner.Start(context.Background(), ports.ExecSpec{
			Command: bin,
			Args:    args,
			UsePTY:  true,
		})
		if err != nil {
			return v1.SessionInfo{}, err
		}

		s.registerHandle(&activeHandle{
			info:   info,
			stdin:  handle.Stdin(),
			closer: handle.KillGroup,
		}, handle.Stdout())

	case v1.SessionSerial:
		if s.serialOpener == nil {
			return v1.SessionInfo{}, errors.New("serial opener not configured")
		}

		baud := conn.BaudRate
		if baud == 0 {
			baud = 115200
		}

		port, err := s.serialOpener.Open(ports.SerialConfig{
			Port:     conn.SerialPort,
			BaudRate: baud,
			DataBits: 8,
			StopBits: 1,
			Parity:   "N",
		})
		if err != nil {
			return v1.SessionInfo{}, err
		}

		s.registerHandle(&activeHandle{
			info:   info,
			stdin:  port,
			closer: port.Close,
		}, port)

	case v1.SessionGDB:
		if s.debugProbe == nil {
			return v1.SessionInfo{}, errors.New("debug probe not configured")
		}

		gdbPort := conn.GDBPort
		if gdbPort == 0 {
			gdbPort = 3333
		}

		handle, err := s.debugProbe.StartServer(
			context.Background(),
			conn.BoardID,
			gdbPort,
		)
		if err != nil {
			return v1.SessionInfo{}, err
		}

		s.registerHandle(&activeHandle{
			info:   info,
			stdin:  handle.Stdin(),
			closer: handle.KillGroup,
		}, handle.Stdout())

	default:
		return v1.SessionInfo{}, fmt.Errorf(
			"unsupported session kind %q",
			conn.Kind,
		)
	}

	return info, nil
}

func (s *ServiceImpl) registerHandle(h *activeHandle, reader io.Reader) {
	s.mu.Lock()
	s.sessions[h.info.ID] = h
	s.mu.Unlock()

	go func() {
		scanner := bufio.NewScanner(reader)

		for scanner.Scan() {
			if s.bus != nil {
				_ = s.bus.Publish(context.Background(), events.DomainEvent{
					ID:          fmt.Sprintf("out-%d", time.Now().UnixNano()),
					Topic:       "SessionOutputChunk",
					AggregateID: h.info.ID,
					OccurredAt:  time.Now().UTC(),
					Payload:     scanner.Text(),
				})
			}
		}
	}()
}

func (s *ServiceImpl) StopSession(ctx context.Context, sessionID string) error {
	s.mu.Lock()

	h, ok := s.sessions[sessionID]
	if ok {
		h.info.Active = false
		delete(s.sessions, sessionID)
	}

	s.mu.Unlock()

	if !ok {
		return errors.New("session not found")
	}

	if h.closer != nil {
		_ = h.closer()
	}

	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "SessionClosed",
			AggregateID: sessionID,
			OccurredAt:  time.Now().UTC(),
			Payload:     h.info,
		})
	}

	return nil
}

func (s *ServiceImpl) WriteSessionInput(
	_ context.Context,
	sessionID string,
	data []byte,
) error {
	s.mu.RLock()
	h, ok := s.sessions[sessionID]
	s.mu.RUnlock()

	if !ok {
		return errors.New("active session not found")
	}

	if h.stdin == nil {
		return errors.New("session stdin is closed")
	}

	_, err := h.stdin.Write(data)
	return err
}

func (s *ServiceImpl) ToggleBreakpoint(
	_ context.Context,
	sessionID string,
	location string,
) (v1.SessionInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	h, ok := s.sessions[sessionID]
	if !ok {
		return v1.SessionInfo{}, errors.New("session not found")
	}

	for i, bp := range h.info.Breakpoints {
		if bp == location {
			h.info.Breakpoints = append(
				h.info.Breakpoints[:i],
				h.info.Breakpoints[i+1:]...,
			)
			return h.info, nil
		}
	}

	h.info.Breakpoints = append(h.info.Breakpoints, location)
	return h.info, nil
}

func (s *ServiceImpl) GetSession(
	_ context.Context,
	sessionID string,
) (v1.SessionInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	h, ok := s.sessions[sessionID]
	if !ok {
		return v1.SessionInfo{}, errors.New("session not found")
	}

	return h.info, nil
}

func (s *ServiceImpl) ListActiveSessions(
	_ context.Context,
) ([]v1.SessionInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]v1.SessionInfo, 0, len(s.sessions))

	for _, h := range s.sessions {
		out = append(out, h.info)
	}

	return out, nil
}

func (s *ServiceImpl) ListSerialPorts(
	_ context.Context,
) ([]string, error) {
	patterns := []string{
		"/dev/ttyUSB*",
		"/dev/ttyACM*",
	}

	result := make([]string, 0)

	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf(
				"failed to scan serial devices using %q: %w",
				pattern,
				err,
			)
		}

		result = append(result, matches...)
	}

	sort.Strings(result)

	return result, nil
}
