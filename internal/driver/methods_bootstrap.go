package driver

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Bootstrap checks the fixed point before publishing a compiler. Each native
// stage must translate the same ATL sources without calling the Go frontend.
func (c Config) Bootstrap(root, dir string) (string, error) {
	if c.Log == nil {
		c.Log = io.Discard
	}

	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}

	c.Options.Release = true
	entry := filepath.Join(root, "src", "compiler", "main.atl")
	first, err := c.Build(entry, "build")
	if err != nil {
		return "", err
	}

	tools, err := findTools(c.Cache)
	if err != nil {
		return "", err
	}

	work, err := os.MkdirTemp(tools.cache, "bootstrap-")
	if err != nil {
		return "", err
	}

	defer os.RemoveAll(work)
	previous := first.Path
	var assembly []byte
	for stage := 2; stage <= 3; stage++ {
		start := time.Now()
		path := filepath.Join(work, fmt.Sprintf("stage%d.s", stage))
		exe := filepath.Join(work, fmt.Sprintf("stage%d.exe", stage))
		command := exec.Command(previous, "asm", entry, path, "stdlib")
		command.Dir = root
		if log, err := command.CombinedOutput(); err != nil {
			return "", fmt.Errorf("stage %d failed: %w\n%s", stage, err, log)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}

		if stage == 3 && !bytes.Equal(assembly, data) {
			return "", fmt.Errorf("bootstrap failed: stage 2 and 3 assembly differs")
		}
		assembly = data
		if err = tools.link(string(data), exe, true, func(string) {}); err != nil {
			return "", err
		}

		if stage == 3 {
			left, err := hashFile(previous)
			if err != nil {
				return "", err
			}

			right, err := hashFile(exe)
			if err != nil {
				return "", err
			}

			if left != right {
				return "", fmt.Errorf(
					"bootstrap failed: stage 2 and 3 executables differ (%s vs %s)",
					left,
					right,
				)
			}
		}

		if c.Timings {
			fmt.Fprintf(
				c.Log,
				"stage %d        %s\n",
				stage,
				time.Since(start).Round(time.Microsecond),
			)
		}
		previous = exe
	}
	if err = copyFile(tools.runtime, filepath.Join(dir, "runtime.o")); err != nil {
		return "", err
	}

	files, err := filepath.Glob(filepath.Join(root, "stdlib", "*.atl"))
	if err != nil {
		return "", err
	}

	for _, src := range files {
		if err = copyFile(src, filepath.Join(dir, "stdlib", filepath.Base(src))); err != nil {
			return "", err
		}
	}
	target := filepath.Join(dir, "atlc.exe")
	if err = CopyOutput(previous, target); err != nil {
		return "", err
	}

	return target, nil
}
