package multipass

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	upgradeReady   = "ready"
	upgradeWorking = "working"
	upgradeFailed  = "failed"
)

// pausedFile is the instances that were running when an OS upgrade asked the
// module to stop them. The unit is stopped after that, so the list has to be
// on disk for the resume that runs once the unit is back.
type pausedFile struct {
	Names []string `json:"names"`
	State string   `json:"state"`
	Error string   `json:"error,omitempty"`
}

func (c *Client) stateDir() string {
	if c.stateDirectory != "" {
		return c.stateDirectory
	}
	if dir := os.Getenv("CASAOS_MULTIPASS_STATE_DIR"); dir != "" {
		return dir
	}
	return "/var/lib/casaos"
}

func (c *Client) pausedPath() string {
	return filepath.Join(c.stateDir(), "multipass-paused.json")
}

// PrepareUpgrade stops running instances in the background. It is safe to call
// again while that work is still going.
func (c *Client) PrepareUpgrade(context.Context) error {
	c.mu.Lock()
	if c.upgrade == upgradeWorking {
		c.mu.Unlock()
		return nil
	}
	c.upgrade = upgradeWorking
	c.mu.Unlock()
	go c.runPrepare()
	return nil
}

// UpgradeState is what an OS upgrade polls: ready, working, or failed.
func (c *Client) UpgradeState() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.upgrade {
	case upgradeWorking:
		return upgradeWorking
	case upgradeFailed:
		return upgradeFailed
	default:
		return upgradeReady
	}
}

// ResumeUpgrade starts the instances that were running when the upgrade began.
func (c *Client) ResumeUpgrade(ctx context.Context) error {
	paused, err := c.readPaused()
	if err != nil {
		return err
	}
	if _, err := c.binary(); err == nil {
		for _, name := range paused.Names {
			if err := c.Action(ctx, name, "start", false); err != nil {
				return err
			}
		}
	}
	return c.writePaused(pausedFile{State: upgradeReady})
}

func (c *Client) runPrepare() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	fail := func(err error) {
		_ = c.writePaused(pausedFile{State: upgradeFailed, Error: err.Error()})
		c.mu.Lock()
		c.upgrade = upgradeFailed
		c.mu.Unlock()
	}

	if c.jobRunning() {
		fail(ErrBusy)
		return
	}
	// The CLI is what can stop a guest. A host that has none (or is not Linux)
	// has nothing running to pause.
	if _, err := c.binary(); err != nil {
		if err := c.writePaused(pausedFile{State: upgradeReady}); err != nil {
			fail(err)
			return
		}
		c.mu.Lock()
		c.upgrade = upgradeReady
		c.mu.Unlock()
		return
	}
	list, err := c.List(ctx)
	if err != nil {
		fail(err)
		return
	}
	var running []string
	for _, item := range list {
		if item.State == "Running" {
			running = append(running, item.Name)
		}
	}
	if err := c.writePaused(pausedFile{Names: running, State: upgradeWorking}); err != nil {
		fail(err)
		return
	}
	for _, name := range running {
		if err := c.Action(ctx, name, "stop", false); err != nil {
			if err := c.Action(ctx, name, "stop", true); err != nil {
				fail(err)
				return
			}
		}
	}
	if err := c.writePaused(pausedFile{Names: running, State: upgradeReady}); err != nil {
		fail(err)
		return
	}
	c.mu.Lock()
	c.upgrade = upgradeReady
	c.mu.Unlock()
}

func (c *Client) jobRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return jobBusy(c.install) || jobBusy(c.launch)
}

func (c *Client) readPaused() (pausedFile, error) {
	raw, err := os.ReadFile(c.pausedPath())
	if os.IsNotExist(err) {
		return pausedFile{State: upgradeReady}, nil
	}
	if err != nil {
		return pausedFile{}, err
	}
	var paused pausedFile
	if err := json.Unmarshal(raw, &paused); err != nil {
		return pausedFile{}, err
	}
	return paused, nil
}

func (c *Client) writePaused(paused pausedFile) error {
	if err := os.MkdirAll(c.stateDir(), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(paused)
	if err != nil {
		return err
	}
	return os.WriteFile(c.pausedPath(), raw, 0o600)
}
