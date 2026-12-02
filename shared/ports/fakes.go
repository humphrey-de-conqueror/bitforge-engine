package ports

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
)

// FakeProcessRunner simulates LookPath and command execution in unit/integration tests.
type FakeProcessRunner struct {
	mu          sync.Mutex
	Binaries    map[string]string
	Outputs     map[string]string
	Errors      map[string]error
	ExecutedLog []ExecSpec
}

func NewFakeProcessRunner() *FakeProcessRunner {
	return &FakeProcessRunner{
		Binaries: make(map[string]string),
		Outputs:  make(map[string]string),
		Errors:   make(map[string]error),
	}
}

func (f *FakeProcessRunner) LookPath(_ context.Context, binary string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.Binaries[binary]; ok {
		return p, nil
	}
	return "", fmt.Errorf("executable %q not found in PATH", binary)
}

func (f *FakeProcessRunner) Start(_ context.Context, spec ExecSpec) (ProcessHandle, error) {
	f.mu.Lock()
	f.ExecutedLog = append(f.ExecutedLog, spec)
	out := f.Outputs[spec.Command]
	err := f.Errors[spec.Command]
	f.mu.Unlock()

	return &fakeHandle{
		stdout: bytes.NewBufferString(out),
		stderr: &bytes.Buffer{},
		stdin:  &nopWriteCloser{&bytes.Buffer{}},
		waitErr: err,
	}, nil
}

type fakeHandle struct {
	stdout  io.Reader
	stderr  io.Reader
	stdin   io.WriteCloser
	waitErr error
}

func (h *fakeHandle) Stdout() io.Reader       { return h.stdout }
func (h *fakeHandle) Stderr() io.Reader       { return h.stderr }
func (h *fakeHandle) Stdin() io.WriteCloser   { return h.stdin }
func (h *fakeHandle) Wait() error             { return h.waitErr }
func (h *fakeHandle) KillGroup() error        { return nil }

type nopWriteCloser struct{ io.Writer }

func (n *nopWriteCloser) Close() error { return nil }