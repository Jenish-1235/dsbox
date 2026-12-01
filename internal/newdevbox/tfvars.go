package newdevbox

import (
	"fmt"
	"strconv"
	"strings"
)

// TFVars renders a's tfvars file, laid out as tofu fmt would. Every answer is
// written, defaults included, so the file records what was chosen. Agent
// cloud access creates resources, so it is infra's agent_cloud variable;
// every other feature is set up on the machine and goes in features.
func TFVars(a Answers) []byte {
	agentCloud := Has(a.Features, AgentCloud)
	vars := []tfvar{
		{"region", hclString(a.Region)},
		{"aws_profile", hclString(a.Profile)},
		{"expected_account_id", hclString(a.AccountID)},
		{"owner", hclString(a.Owner)},
		{"alert_email", hclString(a.AlertEmail)},
		{"instance_type", hclString(a.InstanceType)},
		{"data_volume_gb", strconv.Itoa(a.DataVolumeGB)},
		{"monthly_budget_usd", strconv.Itoa(a.BudgetUSD)},
		{"features", hclList(machineFeatures(a.Features))},
		{"agent_cloud", strconv.FormatBool(agentCloud)},
	}
	if agentCloud {
		vars = append(vars, tfvar{"agent_vpc_cidr", hclString(a.AgentVPCCIDR)})
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# The devbox %s, written by just new-devbox. Edit it freely, then\n", a.Name)
	fmt.Fprintf(&b, "# just infra-plan %s. features is what ds setup offers on the devbox at\n", a.Name)
	b.WriteString("# first login. No keys here: each is asked on the devbox that uses it.\n")
	writeAligned(&b, vars)
	return []byte(b.String())
}

type tfvar struct{ name, value string }

// writeAligned lines the = signs up, as tofu fmt does for consecutive
// assignments, so tofu fmt -check passes on the file as written.
func writeAligned(b *strings.Builder, vars []tfvar) {
	width := 0
	for _, v := range vars {
		width = max(width, len(v.name))
	}
	for _, v := range vars {
		fmt.Fprintf(b, "%-*s = %s\n", width, v.name, v.value)
	}
}

// machineFeatures are the features set up on the machine: all but agent
// cloud access, which is a variable of its own.
func machineFeatures(fs []Feature) []string {
	var names []string
	for _, f := range InCatalogOrder(fs) {
		if f != AgentCloud {
			names = append(names, string(f))
		}
	}
	return names
}

func hclList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = hclString(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// hclString quotes s for HCL. HCL knows fewer escapes than Go (no \a or \x),
// so other control characters are written as \u, and it reads ${ and %{
// inside a string as a template, so those are doubled to stay literal.
func hclString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	q := strings.ReplaceAll(b.String(), "${", "$${")
	return strings.ReplaceAll(q, "%{", "%%{")
}
