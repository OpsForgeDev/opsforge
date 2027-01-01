package execution

import (
	"os"
	"strings"
	"testing"
)

// The installer writes what CheckDocker expects, where it expects it.
func TestInstallerWritesTheDockerConfig(t *testing.T) {
	b, err := os.ReadFile("../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"docker_home=" + DockerHome + "\n", "printf '" + strings.TrimSuffix(DockerConfig, "\n") + "\\n'"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("scripts/install.sh does not have %q", want)
		}
	}
}
