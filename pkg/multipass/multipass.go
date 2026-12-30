// Package multipass drives Canonical Multipass from the module: detect it, install
// it, and create, list and run Ubuntu (and other Multipass) instances.
//
// Every command is argv, never a shell string. Tests inject a runner.
package multipass

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	snapBinary     = "/snap/bin/multipass"
	defaultTimeout = 30 * time.Second
	launchTimeout  = 6 * time.Minute
	installTimeout = 15 * time.Minute
)

var (
	ErrInvalid      = errors.New("the request is refused")
	ErrNotInstalled = errors.New("Multipass is not installed")
	ErrNoKVM        = errors.New("this machine has no KVM (/dev/kvm)")
	ErrBusy         = errors.New("another Multipass job is running")
	ErrNotFound     = errors.New("no such instance")
	ErrUnsupported  = errors.New("Multipass is not supported on this host")
)

type invalid string

func (i invalid) Error() string        { return string(i) }
func (i invalid) Is(target error) bool { return target == ErrInvalid }

// Runner runs one command and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) (string, error)

// Client talks to the Multipass CLI.
type Client struct {
	run      Runner
	lookPath func(string) (string, error)
	stat     func(string) (os.FileInfo, error)
	now      func() time.Time

	mu             sync.Mutex
	install        Job
	launch         Job
	upgrade        string
	stateDirectory string

	cardMu        sync.Mutex
	cardAt        time.Time
	cardStatus    Status
	cardInstances []Instance
	cardCached    bool
}

// Default is the client the API uses.
var Default = New()

// UseStateDir keeps the OS-upgrade record in dir. Tests use it.
func (c *Client) UseStateDir(dir string) { c.stateDirectory = dir }

func New() *Client {
	return &Client{
		run:      runCommand,
		lookPath: exec.LookPath,
		stat:     os.Stat,
		now:      time.Now,
		install:  Job{State: StateIdle},
		launch:   Job{State: StateIdle},
	}
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "PATH="+withSnapPath(os.Getenv("PATH")))
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func withSnapPath(path string) string {
	if path == "" {
		return "/snap/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	if strings.Contains(path, "/snap/bin") {
		return path
	}
	return path + ":/snap/bin"
}

func (c *Client) binary() (string, error) {
	if _, err := c.stat(snapBinary); err == nil {
		return snapBinary, nil
	}
	if path, err := c.lookPath("multipass"); err == nil {
		return path, nil
	}
	return "", ErrNotInstalled
}

func (c *Client) kvm() bool {
	_, err := c.stat("/dev/kvm")
	return err == nil
}

func (c *Client) call(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	bin, err := c.binary()
	if err != nil {
		return "", err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := c.run(ctx, bin, args...)
	if err != nil {
		if out != "" {
			return out, fmt.Errorf("multipass %s: %s", args[0], out)
		}
		return out, fmt.Errorf("multipass %s: %w", args[0], err)
	}
	return out, nil
}

func (c *Client) hostCall(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.run(ctx, name, args...)
}

func logDir() string {
	if dir := os.Getenv("CASAOS_MULTIPASS_LOG_DIR"); dir != "" {
		return dir
	}
	return "/var/log/casaos"
}

func (c *Client) writeLog(name, text string) {
	_ = os.MkdirAll(logDir(), 0o755)
	_ = os.WriteFile(filepath.Join(logDir(), name), []byte(text), 0o644)
}
