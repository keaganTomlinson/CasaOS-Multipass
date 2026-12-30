package multipass

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCardReturnsInstancesWithoutWaitingOnInfo(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	status, instances := host.client().Card(context.Background())
	if !status.Ready || len(instances) != 2 || instances[0].Name != "calm-squirrel" {
		t.Fatalf("status=%+v instances=%+v", status, instances)
	}
	for _, call := range host.calls {
		if strings.Contains(call, " info ") {
			t.Fatalf("card listed info: %v", host.calls)
		}
	}
}

func TestCardStaysInsideTheDashboardBudgetWhenTheCLIHangs(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	c := host.client()
	c.run = func(ctx context.Context, name string, args ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	start := time.Now()
	status, instances := c.Card(context.Background())
	elapsed := time.Since(start)
	if elapsed > 5*time.Second {
		t.Fatalf("card took %s, dashboard budget is 5s", elapsed)
	}
	if status.Ready || len(instances) != 0 {
		t.Fatalf("hung CLI still looked ready: %+v %+v", status, instances)
	}
	if status.Reason != "daemon" {
		t.Fatalf("reason = %q", status.Reason)
	}
}

func TestCardReusesARecentAnswer(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	c := host.client()
	if _, instances := c.Card(context.Background()); len(instances) != 2 {
		t.Fatalf("instances = %+v", instances)
	}
	first := len(host.calls)
	if first == 0 {
		t.Fatal("card made no CLI calls")
	}
	if _, instances := c.Card(context.Background()); len(instances) != 2 {
		t.Fatalf("cached instances = %+v", instances)
	}
	if len(host.calls) != first {
		t.Fatalf("second card read called the CLI again: %v", host.calls)
	}
}
