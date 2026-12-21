package multipass

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPrepareStopsRunningInstancesAndResumeStartsThem(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	c := host.client()
	c.stateDirectory = t.TempDir()

	if err := c.PrepareUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.UpgradeState() == upgradeWorking && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := c.UpgradeState(); got != upgradeReady {
		t.Fatalf("state = %s, calls = %v", got, host.calls)
	}
	joined := strings.Join(host.calls, "\n")
	if !strings.Contains(joined, "stop calm-squirrel") {
		t.Fatalf("running instance was not stopped: %v", host.calls)
	}
	if strings.Contains(joined, "stop primary") {
		t.Fatalf("stopped instance was stopped again: %v", host.calls)
	}

	if err := c.ResumeUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(host.calls, "\n"), "start calm-squirrel") {
		t.Fatalf("resume did not start it: %v", host.calls)
	}
}

func TestPrepareIsReadyWhenMultipassIsMissing(t *testing.T) {
	host := &fakeHost{kvm: true}
	c := host.client()
	c.stateDirectory = t.TempDir()
	if err := c.PrepareUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.UpgradeState() == upgradeWorking && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if c.UpgradeState() != upgradeReady {
		t.Fatalf("state = %s", c.UpgradeState())
	}
	if err := c.ResumeUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareFailsWhenAStopFails(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true, fail: map[string]error{
		"stop calm-squirrel":         errors.New("refused"),
		"stop --force calm-squirrel": errors.New("refused"),
	}}
	c := host.client()
	c.stateDirectory = t.TempDir()
	if err := c.PrepareUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.UpgradeState() == upgradeWorking && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if c.UpgradeState() != upgradeFailed {
		t.Fatalf("state = %s, calls = %v", c.UpgradeState(), host.calls)
	}
}
