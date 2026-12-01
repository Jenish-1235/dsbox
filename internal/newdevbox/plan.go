package newdevbox

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Plan is what a saved OpenTofu plan would do to managed resources, by
// address. Data sources are only read, so they aren't listed.
type Plan struct {
	Create, Update, Replace, Delete []string
}

// Destructive reports whether the plan would delete or replace anything,
// which a new devbox's plan never should.
func (p Plan) Destructive() bool { return len(p.Delete)+len(p.Replace) > 0 }

// ReadPlan reads the output of tofu show -json <plan file>.
func ReadPlan(showJSON []byte) (Plan, error) {
	var doc struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Mode    string `json:"mode"`
			Change  struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal(showJSON, &doc); err != nil {
		return Plan{}, fmt.Errorf("read the plan: %w", err)
	}
	var p Plan
	for _, rc := range doc.ResourceChanges {
		if rc.Mode != "managed" {
			continue
		}
		switch a := rc.Change.Actions; {
		case slices.Equal(a, []string{"create"}):
			p.Create = append(p.Create, rc.Address)
		case slices.Equal(a, []string{"update"}):
			p.Update = append(p.Update, rc.Address)
		case slices.Equal(a, []string{"delete"}):
			p.Delete = append(p.Delete, rc.Address)
		case slices.Contains(a, "delete") && slices.Contains(a, "create"):
			p.Replace = append(p.Replace, rc.Address)
		}
	}
	return p, nil
}
