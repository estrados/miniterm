package pty_test

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	ptyPkg "github.com/user/miniterminal/pty"
)

func TestSpawnAndClose(t *testing.T) {
	sess, err := ptyPkg.Spawn(24, 80)
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestWriteAndRead(t *testing.T) {
	sess, err := ptyPkg.Spawn(24, 80)
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}
	defer sess.Close()

	// Write a command to the shell
	_, err = sess.Write([]byte("echo hello_pty_test\n"))
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Read output until we see our marker string
	var buf bytes.Buffer
	tmp := make([]byte, 1024)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for output, got: %q", buf.String())
		default:
		}
		n, err := sess.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if strings.Contains(buf.String(), "hello_pty_test") {
			return // success
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("Read error: %v", err)
		}
	}
	if !strings.Contains(buf.String(), "hello_pty_test") {
		t.Fatalf("expected output to contain 'hello_pty_test', got: %q", buf.String())
	}
}

func TestSpawnFromConfigLocal(t *testing.T) {
	sess, err := ptyPkg.SpawnFromConfig(ptyPkg.ConnectConfig{
		Mode: "local",
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("SpawnFromConfig local failed: %v", err)
	}
	defer sess.Close()

	_, err = sess.Write([]byte("echo config_local_test\n"))
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	var buf bytes.Buffer
	tmp := make([]byte, 1024)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for output, got: %q", buf.String())
		default:
		}
		n, err := sess.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if strings.Contains(buf.String(), "config_local_test") {
			return
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("Read error: %v", err)
		}
	}
}

func TestSpawnFromConfigEmptyModeIsLocal(t *testing.T) {
	sess, err := ptyPkg.SpawnFromConfig(ptyPkg.ConnectConfig{
		Mode: "",
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		t.Fatalf("SpawnFromConfig empty mode failed: %v", err)
	}
	sess.Close()
}

func TestSpawnFromConfigSSHRequiresHost(t *testing.T) {
	_, err := ptyPkg.SpawnFromConfig(ptyPkg.ConnectConfig{
		Mode: "ssh",
		Rows: 24,
		Cols: 80,
	})
	if err == nil {
		t.Fatal("expected error for ssh mode without host")
	}
}

func TestSpawnFromConfigUnknownMode(t *testing.T) {
	_, err := ptyPkg.SpawnFromConfig(ptyPkg.ConnectConfig{
		Mode: "invalid",
		Rows: 24,
		Cols: 80,
	})
	if err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

func TestResize(t *testing.T) {
	sess, err := ptyPkg.Spawn(24, 80)
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}
	defer sess.Close()

	// Resize should not error
	if err := sess.Resize(48, 120); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}
}
