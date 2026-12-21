package multipass

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
)

const (
	installLog = "multipass-install.log"
	launchLog  = "multipass-launch.log"

	FailUnsupported = "unsupported"
	FailKVM         = "kvm"
	FailSnap        = "snap"
	FailInstall     = "install"
	FailBusy        = "busy"
	FailLaunch      = "launch"
)

// StartInstall installs snapd if needed, then the Multipass snap. It returns at once.
func (c *Client) StartInstall(ctx context.Context) (Status, error) {
	status := c.Status(ctx)
	if runtime.GOOS != "linux" {
		status.Install = Job{State: StateFailed, ErrorCode: FailUnsupported}
		return status, ErrUnsupported
	}
	if !status.KVM {
		status.Install = Job{State: StateFailed, ErrorCode: FailKVM}
		return status, ErrNoKVM
	}
	if status.Installed {
		status.Install = Job{State: StateSucceeded}
		c.setInstall(status.Install)
		return c.Status(ctx), nil
	}
	c.mu.Lock()
	if jobBusy(c.install) || jobBusy(c.launch) {
		c.mu.Unlock()
		return c.Status(ctx), ErrBusy
	}
	c.install = Job{State: StateRunning, Log: "Installing Multipass\n"}
	c.mu.Unlock()

	go c.runInstall()
	return c.Status(context.Background()), nil
}

func (c *Client) runInstall() {
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()

	var log strings.Builder
	appendLog := func(line string) {
		log.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			log.WriteByte('\n')
		}
		c.setInstall(Job{State: StateRunning, Log: trimLog(log.String())})
		c.writeLog(installLog, log.String())
	}

	fail := func(code string, err error) {
		appendLog(err.Error())
		c.setInstall(Job{State: StateFailed, ErrorCode: code, Log: trimLog(log.String())})
	}

	if _, err := c.hostCall(ctx, defaultTimeout, "snap", "version"); err != nil {
		appendLog("Installing snapd")
		if out, err := c.hostCall(ctx, installTimeout, "apt-get", "install", "-y", "snapd"); err != nil {
			fail(FailSnap, fmt.Errorf("snapd: %s: %w", out, err))
			return
		} else if out != "" {
			appendLog(out)
		}
	}

	appendLog("Installing the multipass snap")
	out, err := c.hostCall(ctx, installTimeout, "snap", "install", "multipass")
	if out != "" {
		appendLog(out)
	}
	if err != nil {
		fail(FailInstall, fmt.Errorf("snap install multipass: %w", err))
		return
	}

	if _, err := c.binary(); err != nil {
		// snap puts the command in /snap/bin; a fresh install may need a moment
		if _, statErr := os.Stat(snapBinary); statErr != nil {
			fail(FailInstall, ErrNotInstalled)
			return
		}
	}
	appendLog("Multipass is installed")
	c.setInstall(Job{State: StateSucceeded, Log: trimLog(log.String())})
}

// StartLaunch launches an instance in the background.
func (c *Client) StartLaunch(ctx context.Context, req LaunchRequest) (Status, error) {
	if err := CheckName(req.Name); err != nil {
		return c.Status(ctx), err
	}
	if err := CheckImage(req.Image); err != nil {
		return c.Status(ctx), err
	}
	if err := CheckCPUs(req.CPUs); err != nil {
		return c.Status(ctx), err
	}
	if err := CheckMemory(req.Memory); err != nil {
		return c.Status(ctx), err
	}
	if err := CheckDisk(req.Disk); err != nil {
		return c.Status(ctx), err
	}
	status := c.Status(ctx)
	if !status.Ready {
		return status, ErrNotInstalled
	}
	c.mu.Lock()
	if jobBusy(c.install) || jobBusy(c.launch) {
		c.mu.Unlock()
		return c.Status(ctx), ErrBusy
	}
	c.launch = Job{State: StateRunning, Name: req.Name, Log: "Launching " + req.Name + "\n"}
	c.mu.Unlock()

	go c.runLaunch(req)
	return c.Status(context.Background()), nil
}

func (c *Client) runLaunch(req LaunchRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), launchTimeout)
	defer cancel()
	c.writeLog(launchLog, "Launching "+req.Name+"\n")
	err := c.Launch(ctx, req)
	if err != nil {
		job := Job{State: StateFailed, ErrorCode: FailLaunch, Name: req.Name, Log: err.Error()}
		c.setLaunch(job)
		c.writeLog(launchLog, job.Log+"\n")
		return
	}
	job := Job{State: StateSucceeded, Name: req.Name, Log: "Launched " + req.Name}
	c.setLaunch(job)
	c.writeLog(launchLog, job.Log+"\n")
}
