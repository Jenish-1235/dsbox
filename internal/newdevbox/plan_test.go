package newdevbox

import (
	"slices"
	"testing"
)

// Ways the summary goes wrong: data sources counted as created, a replacement
// (either order of its two actions) missed or counted as a create, and no-op
// resources listed.
func TestReadPlan(t *testing.T) {
	show := `{"resource_changes": [
		{"address": "data.aws_vpc.default", "mode": "data", "change": {"actions": ["read"]}},
		{"address": "aws_instance.devbox", "mode": "managed", "change": {"actions": ["create"]}},
		{"address": "aws_ebs_volume.data", "mode": "managed", "change": {"actions": ["no-op"]}},
		{"address": "aws_budgets_budget.monthly", "mode": "managed", "change": {"actions": ["update"]}},
		{"address": "aws_iam_role.dlm", "mode": "managed", "change": {"actions": ["delete", "create"]}},
		{"address": "aws_iam_role.devbox", "mode": "managed", "change": {"actions": ["create", "delete"]}},
		{"address": "aws_vpc.agents[0]", "mode": "managed", "change": {"actions": ["delete"]}}
	]}`
	p, err := ReadPlan([]byte(show))
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, got []string, want ...string) {
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", what, got, want)
		}
	}
	check("create", p.Create, "aws_instance.devbox")
	check("update", p.Update, "aws_budgets_budget.monthly")
	check("replace", p.Replace, "aws_iam_role.dlm", "aws_iam_role.devbox")
	check("delete", p.Delete, "aws_vpc.agents[0]")
	if !p.Destructive() {
		t.Error("a plan that deletes isn't destructive")
	}
}

func TestReadPlanOnlyCreates(t *testing.T) {
	p, err := ReadPlan([]byte(`{"resource_changes": [{"address": "aws_instance.devbox", "mode": "managed", "change": {"actions": ["create"]}}]}`))
	if err != nil || p.Destructive() {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func TestReadPlanRefusesWhatIsntJSON(t *testing.T) {
	if _, err := ReadPlan([]byte("Plan: 3 to add")); err == nil {
		t.Fatal("text accepted as a plan")
	}
}
