package pty

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/creack/pty"
)

// ConnectConfig holds parameters for creating a PTY session.
type ConnectConfig struct {
	Mode    string // "local" or "ssh"
	Rows    uint16
	Cols    uint16
	SSHUser string
	SSHHost string
}

// Session represents a single PTY shell session.
type Session struct {
	cmd  *exec.Cmd
	ptmx *os.File
	mu   sync.Mutex
}

// WinSize holds terminal dimensions.
type WinSize struct {
	Rows uint16
	Cols uint16
}

// Spawn starts a new shell process attached to a PTY with the given dimensions.
func Spawn(rows, cols uint16) (*Session, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Rows: rows,
		Cols: cols,
	})
	if err != nil {
		return nil, err
	}

	return &Session{cmd: cmd, ptmx: ptmx}, nil
}

// SpawnFromConfig creates a PTY session based on the given config.
// Mode "local" delegates to Spawn. Mode "ssh" runs ssh in a PTY.
func SpawnFromConfig(cfg ConnectConfig) (*Session, error) {
	switch cfg.Mode {
	case "", "local":
		return Spawn(cfg.Rows, cfg.Cols)
	case "ssh":
		if cfg.SSHHost == "" {
			return nil, fmt.Errorf("ssh mode requires a host")
		}
		target := cfg.SSHHost
		if cfg.SSHUser != "" {
			target = cfg.SSHUser + "@" + cfg.SSHHost
		}
		cmd := exec.Command("ssh", "-o", "StrictHostKeyChecking=accept-new", target)
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
		ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
			Rows: cfg.Rows,
			Cols: cfg.Cols,
		})
		if err != nil {
			return nil, fmt.Errorf("ssh spawn: %w", err)
		}
		return &Session{cmd: cmd, ptmx: ptmx}, nil
	default:
		return nil, fmt.Errorf("unknown mode: %q", cfg.Mode)
	}
}

// Read reads output from the PTY into buf. Returns bytes read and any error.
func (s *Session) Read(buf []byte) (int, error) {
	return s.ptmx.Read(buf)
}

// Write sends input to the PTY.
func (s *Session) Write(data []byte) (int, error) {
	return s.ptmx.Write(data)
}

// Resize changes the PTY window size.
func (s *Session) Resize(rows, cols uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return pty.Setsize(s.ptmx, &pty.Winsize{Rows: rows, Cols: cols})
}

// Reader returns an io.Reader for the PTY output.
func (s *Session) Reader() io.Reader {
	return s.ptmx
}

// Close terminates the PTY session and kills the shell process.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.ptmx.Close()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
	}
	return err
}
