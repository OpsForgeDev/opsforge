package execution

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// Change is one resource or output in a plan. Values are never kept: they can
// hold secrets.
type Change struct {
	Address string `json:"address"`
	Action  string `json:"action"`
}

// Counts of planned resource changes.
type Counts struct {
	Create  int `json:"create"`
	Update  int `json:"update"`
	Delete  int `json:"delete"`
	Replace int `json:"replace"`
}

// Summary is what a person reviews before apply.
type Summary struct {
	Counts  Counts   `json:"counts"`
	Changes []Change `json:"changes"`
	Outputs []Change `json:"outputs"`
	// Provisioners run commands during apply and do not show as changes.
	Provisioners []string `json:"provisioners"`
	// Externals are external data sources: each runs a program.
	Externals []string `json:"externals"`
}

// String renders the summary, escaped.
func (s Summary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "create %d, update %d, delete %d, replace %d\n", s.Counts.Create, s.Counts.Update, s.Counts.Delete, s.Counts.Replace)
	for _, c := range s.Changes {
		fmt.Fprintf(&b, "  %-8s %s\n", c.Action, operation.Escape(c.Address))
	}
	for _, c := range s.Outputs {
		fmt.Fprintf(&b, "  %-8s output %s\n", c.Action, operation.Escape(c.Address))
	}
	for _, p := range s.Provisioners {
		fmt.Fprintf(&b, "  RUNS     %s\n", operation.Escape(p))
	}
	for _, e := range s.Externals {
		fmt.Fprintf(&b, "  RUNS     %s external data source\n", operation.Escape(e))
	}
	return b.String()
}

// planKeys are the documented plan properties, plus those Terraform 1.17 writes.
var planKeys = []string{"format_version", "terraform_version", "timestamp", "prior_state", "applyable", "complete",
	"errored", "configuration", "planned_values", "proposed_unknown", "variables", "resource_changes",
	"resource_drift", "relevant_attributes", "output_changes", "checks"}

// Effects this summary cannot show. A plan that has any is refused.
var unsupportedKeys = []string{"action_invocations", "deferred_changes", "deferred_action_invocations"}

func checkKeys(data []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return errors.New("unreadable plan JSON")
	}
	for k, v := range top {
		switch empty := string(v) == "null" || string(v) == "[]" || string(v) == "{}"; {
		case slices.Contains(planKeys, k), empty:
		case slices.Contains(unsupportedKeys, k):
			return fmt.Errorf("the plan has %s, which OpsForge cannot show for review; refusing to summarize", k)
		default:
			return fmt.Errorf("the plan has an unknown property %s; refusing to summarize", operation.Escape(k))
		}
	}
	return nil
}

type module struct {
	Resources []struct {
		Address      string `json:"address"`
		Mode         string `json:"mode"`
		Type         string `json:"type"`
		Provisioners []struct {
			Type string `json:"type"`
		} `json:"provisioners"`
	} `json:"resources"`
	ModuleCalls map[string]struct {
		Module module `json:"module"`
	} `json:"module_calls"`
}

func (m module) provisioners(prefix string, out []string) []string {
	for _, r := range m.Resources {
		for _, p := range r.Provisioners {
			out = append(out, prefix+r.Address+" provisioner "+p.Type)
		}
	}
	for name, c := range m.ModuleCalls {
		out = c.Module.provisioners(prefix+"module."+name+".", out)
	}
	return out
}

func (m module) externals(prefix string, out []string) []string {
	for _, r := range m.Resources {
		if r.Mode == "data" && r.Type == "external" {
			out = append(out, prefix+r.Address)
		}
	}
	for name, c := range m.ModuleCalls {
		out = c.Module.externals(prefix+"module."+name+".", out)
	}
	return out
}

func action(actions []string) (string, error) {
	switch strings.Join(actions, ",") {
	case "no-op", "read":
		return "", nil
	case "create", "update", "delete", "forget":
		return actions[0], nil
	case "delete,create", "create,delete":
		return "replace", nil
	case "create,forget":
		return "replace", nil
	}
	return "", errors.New("unknown plan action; refusing to summarize")
}

// Summarize reads `terraform show -json <plan>` output (format version 1.x).
func Summarize(data []byte) (Summary, error) {
	type change struct {
		Actions   []string         `json:"actions"`
		Importing *json.RawMessage `json:"importing"`
	}
	var plan struct {
		FormatVersion   string `json:"format_version"`
		Errored         bool   `json:"errored"`
		ResourceChanges []struct {
			Address string `json:"address"`
			Deposed string `json:"deposed"`
			Change  change `json:"change"`
		} `json:"resource_changes"`
		OutputChanges map[string]change `json:"output_changes"`
		Configuration struct {
			RootModule module `json:"root_module"`
		} `json:"configuration"`
	}
	s := Summary{Changes: []Change{}, Outputs: []Change{}, Provisioners: []string{}, Externals: []string{}}
	if err := checkKeys(data); err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		return s, errors.New("unreadable plan JSON")
	}
	if !strings.HasPrefix(plan.FormatVersion, "1.") || plan.Errored {
		return s, errors.New("unsupported plan format, or the plan has errors")
	}
	for _, r := range plan.ResourceChanges {
		a, err := action(r.Change.Actions)
		if err != nil {
			return s, err
		}
		if a == "" && r.Change.Importing != nil {
			a = "import"
		}
		switch a {
		case "":
			continue
		case "create":
			s.Counts.Create++
		case "update":
			s.Counts.Update++
		case "delete":
			s.Counts.Delete++
		case "replace":
			s.Counts.Replace++
		}
		s.Changes = append(s.Changes, Change{r.Address, a})
	}
	for name, c := range plan.OutputChanges {
		a, err := action(c.Actions)
		if err != nil {
			return s, err
		}
		if a != "" {
			s.Outputs = append(s.Outputs, Change{name, a})
		}
	}
	s.Provisioners = plan.Configuration.RootModule.provisioners("", s.Provisioners)
	slices.Sort(s.Provisioners)
	s.Externals = plan.Configuration.RootModule.externals("", s.Externals)
	slices.Sort(s.Externals)
	slices.SortFunc(s.Outputs, func(a, b Change) int { return strings.Compare(a.Address, b.Address) })
	return s, nil
}
