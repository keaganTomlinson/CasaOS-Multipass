package route

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/keaganTomlinson/CasaOS-Multipass/pkg/multipass"
)

func TestCardStaysInsideTheDashboardBounds(t *testing.T) {
	instances := make([]multipass.Instance, 0, 9)
	for i := 0; i < 9; i++ {
		instances = append(instances, multipass.Instance{Name: "guest-" + string(rune('a'+i)), State: "Running"})
	}
	card := buildCard(multipass.Status{Supported: true, Installed: true, Ready: true}, instances)
	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"success"`) {
		t.Fatalf("card is wrapped: %s", raw)
	}
	if card.Schema != 1 || card.Link.Path != "/" || len(card.Rows) != cardMaxRows {
		t.Fatalf("%+v", card)
	}
	for _, row := range card.Rows {
		if utf8.RuneCountInString(row.Label) < 1 || utf8.RuneCountInString(row.Label) > cardMaxLabel {
			t.Fatalf("label %q", row.Label)
		}
		if row.Action != nil && (row.Action.Method != "POST" || !strings.HasPrefix(row.Action.Path, "/instances/")) {
			t.Fatalf("action %+v", row.Action)
		}
	}
}

func TestCardOffersInstallWhenTheSnapIsMissing(t *testing.T) {
	card := buildCard(multipass.Status{Supported: true, Reason: "not_installed"}, nil)
	if len(card.Actions) != 1 || card.Actions[0].Path != "/install" || card.Actions[0].Method != "POST" {
		t.Fatalf("%+v", card.Actions)
	}
}
