// Package policy holds the compiled rules. Project rules may only restrict.
package policy

import (
	"errors"
	"slices"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

// ErrDenied is returned for anything the rules do not allow.
var ErrDenied = errors.New("policy_denied")

// Check decides whether an operation may be requested for a project and
// environment. It never grants execution: every class needs approval.
func Check(p *project.Project, spec catalog.Spec, environment string) error {
	if _, ok := catalog.Lookup(spec.Name); !ok || spec.Class < 1 || spec.Class > 4 {
		return ErrDenied
	}
	if slices.Contains(p.Deny, spec.Name) {
		return ErrDenied
	}
	if spec.Target == "" {
		if environment != "" {
			return ErrDenied
		}
		return nil
	}
	if _, ok := p.Env(environment); !ok {
		return ErrDenied
	}
	return nil
}
