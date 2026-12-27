package console

import (
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/sdk"
)

// A request file is data: its status is printed like any other field.
func TestStatusIsEscaped(t *testing.T) {
	in, _ := setup(t)
	m := NewModel(sdk.New(in), false, "/")
	m.show(&sdk.Request{ID: "i\x1b[2J", Operation: "terraform.validate", Status: request.Status("x\x1b[2J")})
	if v := m.View(30); strings.Contains(v, "\x1b[2J") {
		t.Fatalf("%q", v)
	}
}
