package driver

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
)

// Bootstrap uses Go only for the seed. That compiler builds, links and
// verifies the next two stages using the same command as a native rebuild.
func (c Config) Bootstrap(root, dir string) (string, error) {
	c.Options.Release = true
	first, err := c.Build(filepath.Join(root, "src", "compiler", "main.atl"), "build")
	if err != nil {
		return "", err
	}

	args := []string{"bootstrap", "-o", dir}
	if c.Timings {
		args = append(args, "-timings")
	}
	args = append(args, root)
	cmd := exec.Command(first.Path, args...)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	if err = cmd.Run(); err != nil {
		return "", fmt.Errorf("native bootstrap: %w\n%s", err, diagnostics.String())
	}

	if c.Log != nil {
		fmt.Fprint(c.Log, diagnostics.String())
	}

	return filepath.Join(dir, "atlc.exe"), nil
}
