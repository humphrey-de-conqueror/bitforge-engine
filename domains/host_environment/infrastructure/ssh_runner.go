package infrastructure

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
	"golang.org/x/crypto/ssh"
)

// SSHProcessRunner executes commands over native SSH on remote cloud build hosts or Linux SBCs.
type SSHProcessRunner struct {
	Spec    envv1.HostConnectionSpec
	Secrets secretsv1.Service
}

func (r *SSHProcessRunner) dial() (*ssh.Client, error) {
	var authMethods []ssh.AuthMethod

	if r.Spec.SSHKeyRef != "" && r.Secrets != nil {
		if resolved, err := r.Secrets.ResolveSecretRef(context.Background(), r.Spec.SSHKeyRef); err == nil {
			if signer, err := ssh.ParsePrivateKey([]byte(resolved.RawValue)); err == nil {
				authMethods = append(authMethods, ssh.PublicKeys(signer))
			}
		}
	}
	// Fallback to standard local SSH keys (~/.ssh/id_ed25519 or ~/.ssh/id_rsa) if no vault key ref was set
	if len(authMethods) == 0 {
		if home, err := os.UserHomeDir(); err == nil {
			for _, name := range []string{"id_ed25519", "id_rsa"} {
				if raw, err := os.ReadFile(filepath.Join(home, ".ssh", name)); err == nil {
					if signer, err := ssh.ParsePrivateKey(raw); err == nil {
						authMethods = append(authMethods, ssh.PublicKeys(signer))
					}
				}
			}
		}
	}

	port := r.Spec.SSHPort
	if port == 0 {
		port = 22
	}
	user := r.Spec.SSHUser
	if user == "" {
		user = "root"
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // Lab/dev runner mode
		Timeout:         10 * time.Second,
	}
	addr := net.JoinHostPort(r.Spec.Address, fmt.Sprintf("%d", port))
	return ssh.Dial("tcp", addr, cfg)
}

func (r *SSHProcessRunner) LookPath(_ context.Context, binary string) (string, error) {
	client, err := r.dial()
	if err != nil {
		return "", err
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()

	out, err := sess.Output("command -v " + binary)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *SSHProcessRunner) Start(ctx context.Context, spec ports.ExecSpec) (ports.ProcessHandle, error) {
	client, err := r.dial()
	if err != nil {
		return nil, err
	}
	sess, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}

	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, err
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, err
	}

	cmdline := spec.Command
	if len(spec.Args) > 0 {
		cmdline += " " + strings.Join(spec.Args, " ")
	}
	if spec.WorkDir != "" {
		cmdline = fmt.Sprintf("mkdir -p %q && cd %q && %s", spec.WorkDir, spec.WorkDir, cmdline)
	}

	if err := sess.Start(cmdline); err != nil {
		sess.Close()
		client.Close()
		return nil, err
	}

	go func() {
		<-ctx.Done()
		_ = sess.Signal(ssh.SIGKILL)
		_ = sess.Close()
	}()

	return &sshHandle{client: client, sess: sess, stdout: stdout, stderr: stderr, stdin: stdin}, nil
}

type sshHandle struct {
	client *ssh.Client
	sess   *ssh.Session
	stdout io.Reader
	stderr io.Reader
	stdin  io.WriteCloser
}

func (h *sshHandle) Stdout() io.Reader     { return h.stdout }
func (h *sshHandle) Stderr() io.Reader     { return h.stderr }
func (h *sshHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *sshHandle) Wait() error {
	err := h.sess.Wait()
	_ = h.sess.Close()
	_ = h.client.Close()
	return err
}
func (h *sshHandle) KillGroup() error {
	_ = h.sess.Signal(ssh.SIGKILL)
	_ = h.sess.Close()
	return h.client.Close()
}

// UploadFileOverSSH streams a local firmware binary over SSH stdin into targetPath on a remote Linux board.
func UploadFileOverSSH(spec envv1.HostConnectionSpec, secSvc secretsv1.Service, localPath, remotePath string) error {
	runner := &SSHProcessRunner{Spec: spec, Secrets: secSvc}
	client, err := runner.dial()
	if err != nil {
		return err
	}
	defer client.Close()

	data, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}

	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()

	sess.Stdin = bytes.NewReader(data)
	return sess.Run(fmt.Sprintf("cat > %q", remotePath))
}