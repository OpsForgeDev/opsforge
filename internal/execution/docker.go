package execution

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DockerHome is the home and config folder of docker in protected mode. The
// installer makes it, owned by root.
const DockerHome = "/usr/local/libexec/opsforge-docker"

// DockerConfig is the whole content of the config.json in it. An entry for a
// login stops docker from looking for a credential helper of its own; the name
// can never be a registry.
const DockerConfig = `{"auths":{"opsforge.invalid":{}}}` + "\n"

// DockerPlugins are the system folders that docker looks for plugins in. They
// are fixed in docker (docker/cli 29.10.2, cli-plugins/manager).
var DockerPlugins = []string{"/usr/local/lib/docker/cli-plugins", "/usr/local/libexec/docker/cli-plugins",
	"/usr/lib/docker/cli-plugins", "/usr/libexec/docker/cli-plugins"}

// CheckDockerHome makes sure that docker, started with home as its only config,
// finds nothing there that can be changed without root. check is the trust rule.
func CheckDockerHome(home string, check func(string) error) error {
	config := filepath.Join(home, "config.json")
	const again = "run the install script again"
	if err := check(config); err != nil {
		return fmt.Errorf("the Docker folder of the protected install is missing or can be changed: %v; %s", err, again)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() != "config.json" {
			return fmt.Errorf("%s does not hold exactly what the protected install put there: it also has %s; remove that", home, e.Name())
		}
	}
	if data, err := os.ReadFile(config); err != nil || string(data) != DockerConfig {
		return fmt.Errorf("%s does not hold exactly what the protected install put there: config.json differs; %s", home, again)
	}
	return nil
}

// CheckPlugins is the same for the system's plugin folders. docker looks there for
// a build and for Compose, not for image inspect, run, push or its version (29.10.2).
func CheckPlugins(dirs []string, check func(string) error) error {
	for _, dir := range dirs {
		// Whoever can change the nearest folder that exists can make the rest.
		top := dir
		for {
			if _, err := os.Lstat(top); !errors.Is(err, fs.ErrNotExist) {
				break
			}
			top = filepath.Dir(top)
		}
		if err := check(top); err != nil {
			return fmt.Errorf("docker looks for plugins in %s, and %v", dir, err)
		}
		if top != dir {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := check(filepath.Join(dir, e.Name())); err != nil {
				return fmt.Errorf("a Docker plugin can be changed without root: %v", err)
			}
		}
	}
	return nil
}

// RemoteBySSH reports whether docker would start ssh for this daemon, which
// reads ~/.ssh/config and can run any command named there.
func RemoteBySSH(dockerHost string) bool { return strings.HasPrefix(dockerHost, "ssh://") }
