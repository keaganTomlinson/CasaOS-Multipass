package route

import (
	"fmt"
	"unicode/utf8"

	"github.com/keaganTomlinson/CasaOS-Multipass/pkg/multipass"
)

// The card is what the dashboard draws on its home screen (card format v1).
// The dashboard refuses the whole card when one bound is passed.
const (
	cardMaxRows  = 8
	cardMaxLabel = 40
	cardMaxValue = 40
)

type cardAction struct {
	Label   string         `json:"label"`
	Method  string         `json:"method"`
	Path    string         `json:"path"`
	Body    map[string]any `json:"body,omitempty"`
	Confirm string         `json:"confirm,omitempty"`
}

type cardRow struct {
	Label  string      `json:"label"`
	Value  string      `json:"value,omitempty"`
	Action *cardAction `json:"action,omitempty"`
}

type cardStatus struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

type cardLink struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

type card struct {
	Schema  int          `json:"schema"`
	Title   string       `json:"title"`
	Icon    string       `json:"icon"`
	Status  cardStatus   `json:"status"`
	Rows    []cardRow    `json:"rows"`
	Actions []cardAction `json:"actions,omitempty"`
	Link    cardLink     `json:"link"`
	Refresh int          `json:"refresh"`
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func buildCard(status multipass.Status, instances []multipass.Instance) card {
	c := card{
		Schema:  1,
		Title:   "Multipass",
		Icon:    "computer-outline",
		Rows:    []cardRow{},
		Link:    cardLink{Label: "Open", Path: "/"},
		Refresh: 30,
	}
	switch {
	case !status.Supported && status.Reason == "kvm":
		c.Status = cardStatus{Level: "danger", Text: "No KVM on this machine"}
		c.Rows = append(c.Rows, cardRow{Label: "Multipass needs /dev/kvm"})
	case !status.Supported:
		c.Status = cardStatus{Level: "warning", Text: "Needs a Linux host"}
		c.Rows = append(c.Rows, cardRow{Label: "Multipass runs on Linux"})
	case !status.Installed:
		c.Status = cardStatus{Level: "warning", Text: "Snap is not installed"}
		c.Rows = append(c.Rows, cardRow{Label: "Install the Multipass snap"})
		if status.Install.State != multipass.StateRunning {
			c.Actions = []cardAction{{Label: "Install", Method: "POST", Path: "/install"}}
		}
	case !status.Ready:
		c.Status = cardStatus{Level: "warning", Text: "Multipass is not ready"}
		c.Rows = append(c.Rows, cardRow{Label: "The Multipass service did not answer"})
	default:
		text := fmt.Sprintf("%d instances", len(instances))
		if len(instances) == 1 {
			text = "1 instance"
		}
		c.Status = cardStatus{Level: "ok", Text: text}
		shown := instances
		if len(instances) > cardMaxRows {
			shown = instances[:cardMaxRows-1]
		}
		for _, item := range shown {
			row := cardRow{Label: cut(item.Name, cardMaxLabel), Value: cut(item.State, cardMaxValue)}
			if multipass.CheckName(item.Name) == nil {
				if item.State == "Running" {
					row.Action = &cardAction{Label: "Stop", Method: "POST", Path: "/instances/" + item.Name + "/stop"}
				} else {
					row.Action = &cardAction{Label: "Start", Method: "POST", Path: "/instances/" + item.Name + "/start"}
				}
			}
			c.Rows = append(c.Rows, row)
		}
		if len(instances) > cardMaxRows {
			c.Rows = append(c.Rows, cardRow{Label: fmt.Sprintf("…and %d more", len(instances)-len(shown))})
		}
		if len(instances) == 0 {
			c.Rows = append(c.Rows, cardRow{Label: "No instance yet", Value: "Launch one from the page"})
		}
	}
	return c
}
