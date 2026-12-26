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
	return b.String()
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
	}
	s := Summary{Changes: []Change{}, Outputs: []Change{}}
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
	slices.SortFunc(s.Outputs, func(a, b Change) int { return strings.Compare(a.Address, b.Address) })
	return s, nil
}
