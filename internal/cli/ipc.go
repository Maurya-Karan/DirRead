package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxPayloadBytes = 1 << 20 // 1 MiB cap against malformed local clients

var ErrAlreadyRunning = errors.New("ipc: another DirRead instance is already running")

type request struct {
	Paths []string `json:"paths"`
}

func socketPath() string {
	switch runtime.GOOS {
	case "windows", "darwin":
		// Both OSes provide a private per-user temp dir; keep the filename short
		// to stay well under the 104/108-byte AF_UNIX sun_path limit.
		return filepath.Join(os.TempDir(), "dr.sock")
	default:
		// Prefer per-user tmpfs ($XDG_RUNTIME_DIR, mode 0700) on Linux.
		if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
			return filepath.Join(dir, "dr.sock")
		}
		return filepath.Join(os.TempDir(), fmt.Sprintf("dr-%d.sock", os.Getuid()))
	}
}

func isAlive(sock string) bool {
	conn, err := net.DialTimeout("unix", sock, 100*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Send forwards absolute directory paths to a running DirRead daemon.
// Returns true only after the daemon confirms receipt.
func Send(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	conn, err := net.DialTimeout("unix", socketPath(), 150*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(400 * time.Millisecond))
	if err := json.NewEncoder(conn).Encode(request{Paths: paths}); err != nil {
		return false
	}

	var ack [1]byte
	n, err := conn.Read(ack[:])
	return err == nil && n == 1 && ack[0] == '1'
}

// Listen binds the single-instance Unix socket and invokes onOpen whenever a
// CLI invocation sends directory paths. Returns ErrAlreadyRunning if a live
// daemon already owns the socket.
func Listen(onOpen func(paths []string)) (func(), error) {
	sock := socketPath()
	if isAlive(sock) {
		return nil, ErrAlreadyRunning
	}
	_ = os.Remove(sock) // clean up stale socket left by an earlier crash

	ln, err := net.Listen("unix", sock)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(sock, 0600)
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // listener closed
			}
			go handleConn(conn, onOpen)
		}
	}()

	cleanup := func() {
		_ = ln.Close()
		_ = os.Remove(sock)
	}
	return cleanup, nil
}

func handleConn(c net.Conn, onOpen func([]string)) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(500 * time.Millisecond))

	var req request
	if err := json.NewDecoder(io.LimitReader(c, maxPayloadBytes)).Decode(&req); err != nil {
		return
	}
	if len(req.Paths) == 0 {
		return
	}

	// Acknowledge receipt immediately so the CLI returns control to the terminal in ~2ms.
	_, _ = c.Write([]byte{'1'})
	go onOpen(req.Paths)
}

// TryDispatch returns true if the process should exit immediately:
// - No args & daemon already running (single-instance guard)
// - CLI args resolved to no valid directories (don't accidentally start a daemon)
// - CLI args handed off to the running daemon
func TryDispatch(args []string) bool {
	if len(args) == 0 {
		return isAlive(socketPath())
	}
	paths := ResolveDirs(args)
	if len(paths) == 0 {
		return true
	}
	return Send(paths)
}

// ResolveDirs turns terminal arguments (like "." or "src docs") into deduplicated,
// existing absolute directory paths.
func ResolveDirs(args []string) []string {
	dirs := make([]string, 0, len(args))
	seen := make(map[string]struct{}, len(args))

	for _, raw := range args {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			continue
		}
		abs = filepath.Clean(abs)

		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			continue
		}

		key := abs
		if runtime.GOOS == "windows" {
			key = strings.ToLower(abs)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dirs = append(dirs, abs)
	}
	return dirs
}
