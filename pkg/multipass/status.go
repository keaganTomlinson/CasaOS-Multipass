package multipass

import (
	"context"
	"runtime"
	"strings"
)

const (
	StateIdle      = "idle"
	StateRunning   = "running"
	StateSucceeded = "succeeded"
	StateFailed    = "failed"
)

// Job is an install or a launch.
type Job struct {
	State     string `json:"state"`
	ErrorCode string `json:"error_code,omitempty"`
	Log       string `json:"log,omitempty"`
	Name      string `json:"name,omitempty"`
}

// Status is whether Multipass can run here, whether it is installed, and the jobs.
type Status struct {
	Supported bool   `json:"supported"`
	KVM       bool   `json:"kvm"`
	Installed bool   `json:"installed"`
	Ready     bool   `json:"ready"`
	Version   string `json:"version,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Install   Job    `json:"install"`
	Launch    Job    `json:"launch"`
}

func (c *Client) Status(ctx context.Context) Status {
	c.mu.Lock()
	install, launch := c.install, c.launch
	c.mu.Unlock()

	status := Status{Install: install, Launch: launch, KVM: c.kvm()}
	if runtime.GOOS != "linux" {
		status.Reason = "linux"
		return status
	}
	if !status.KVM {
		status.Reason = "kvm"
		return status
	}
	status.Supported = true
	if _, err := c.binary(); err != nil {
		status.Reason = "not_installed"
		return status
	}
	status.Installed = true
	version, err := c.Version(ctx)
	if err != nil {
		status.Reason = "daemon"
		return status
	}
	status.Ready = true
	status.Version = version
	return status
}

func (c *Client) setInstall(job Job) {
	c.mu.Lock()
	c.install = job
	c.mu.Unlock()
}

func (c *Client) setLaunch(job Job) {
	c.mu.Lock()
	c.launch = job
	c.mu.Unlock()
}

func (c *Client) currentInstall() Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.install
}

func (c *Client) currentLaunch() Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.launch
}

func jobBusy(job Job) bool {
	return job.State == StateRunning
}

func trimLog(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 32<<10 {
		return s[len(s)-(32<<10):]
	}
	return s
}
