package multipass

import (
	"context"
	"time"
)

// The dashboard reads a module card within 5 seconds. The card path stays under
// that even after the snap is installed: version and list share this budget,
// and a recent answer is reused so overlapping home-screen reads do not each
// wait on the CLI.
const (
	cardBudget   = 4 * time.Second
	cardCacheTTL = 2 * time.Second
)

// Card is the status and instance list GET /v2/multipass/card draws. A CLI that
// misses the budget still yields a card: Ready is false and the list is empty.
func (c *Client) Card(ctx context.Context) (Status, []Instance) {
	if status, instances, ok := c.cachedCard(); ok {
		return status, instances
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, cardBudget)
	defer cancel()

	status := c.Status(ctx)
	var instances []Instance
	if status.Ready {
		list, err := c.listInstances(ctx, cardBudget)
		if err != nil {
			status.Ready = false
			status.Reason = "daemon"
		} else {
			instances = list
		}
	}
	c.storeCard(status, instances)
	return status, instances
}

func (c *Client) cachedCard() (Status, []Instance, bool) {
	c.cardMu.Lock()
	defer c.cardMu.Unlock()
	if !c.cardCached || c.now().Sub(c.cardAt) > cardCacheTTL {
		return Status{}, nil, false
	}
	return c.cardStatus, append([]Instance(nil), c.cardInstances...), true
}

func (c *Client) storeCard(status Status, instances []Instance) {
	c.cardMu.Lock()
	defer c.cardMu.Unlock()
	c.cardAt = c.now()
	c.cardStatus = status
	c.cardInstances = append([]Instance(nil), instances...)
	c.cardCached = true
}
