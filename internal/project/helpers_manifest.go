package project

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func parseManifest(path string, data []byte) (*module, error) {
	m := &module{
		root:     filepath.Dir(path),
		requires: make(map[string]string),
	}
	for i, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		if m.name == "" {
			if len(fields) != 2 || fields[0] != "module" || !syntax.ValidName(fields[1]) ||
				fields[1] == "std" {
				return nil, fmt.Errorf(
					"%s:%d: expected module NAME with a non-reserved identifier",
					path,
					i+1,
				)
			}
			m.name = fields[1]
			continue
		}

		if len(fields) < 4 || fields[0] != "require" || fields[len(fields)-2] != "as" {
			return nil, fmt.Errorf("%s:%d: expected require ../directory as NAME", path, i+1)
		}

		alias := fields[len(fields)-1]
		if !syntax.ValidName(alias) || alias == "std" || alias == m.name || m.requires[alias] != "" {
			return nil, fmt.Errorf("%s:%d: invalid or duplicate module alias %q", path, i+1, alias)
		}

		body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "require"))
		prefix := strings.TrimSpace(strings.TrimSuffix(body, alias))
		directory := strings.TrimSpace(strings.TrimSuffix(prefix, "as"))
		if len(directory) >= 2 && directory[0] == '"' && directory[len(directory)-1] == '"' {
			directory = directory[1 : len(directory)-1]
		} else if len(fields) > 4 {
			return nil, fmt.Errorf("%s:%d: quote paths containing spaces", path, i+1)
		}

		local := filepath.ToSlash(directory)
		if !strings.HasPrefix(local, "./") && !strings.HasPrefix(local, "../") ||
			strings.ContainsAny(local, "\":") {
			return nil, fmt.Errorf(
				"%s:%d: expected a local directory starting with ./ or ../",
				path,
				i+1,
			)
		}
		m.requires[alias] = filepath.Join(m.root, directory)
	}

	if m.name == "" {
		return nil, fmt.Errorf("%s: missing module name", path)
	}

	return m, nil
}
