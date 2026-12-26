package policy

import (
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

func TestPolicy(t *testing.T) {
	p := &project.Project{Environments: []project.Environment{{Name: "dev"}}, Deny: []string{"docker.run"}}
	spec := func(n string) catalog.Spec { s, _ := catalog.Lookup(n); return s }
	if Check(p, spec("terraform.plan"), "dev") != nil || Check(p, spec("terraform.validate"), "") != nil {
		t.Fatal("refused a listed operation")
	}
	for _, c := range []struct{ op, env string }{
		{"terraform.plan", ""}, {"terraform.plan", "prod"}, {"terraform.validate", "dev"}, {"docker.run", "dev"},
	} {
		if Check(p, spec(c.op), c.env) == nil {
			t.Errorf("allowed %+v", c)
		}
	}
	if Check(p, catalog.Spec{Name: "made.up", Class: 1}, "") == nil {
		t.Error("allowed an unknown operation")
	}
}

// S6: an unconfirmed target is production.
func TestS6UnconfirmedIsProduction(t *testing.T) {
	for _, e := range []project.Environment{{}, {Production: false}, {Production: true}, {Confirmed: true, Production: true}} {
		if !e.IsProduction() {
			t.Errorf("%+v treated as not production", e)
		}
	}
	if (project.Environment{Confirmed: true}).IsProduction() {
		t.Error("confirmed non-production treated as production")
	}
}
