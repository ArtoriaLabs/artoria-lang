package driver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/ArtoriaLabs/artoria-lang/internal/project"
)

func buildKey(tc *toolchain, entry string, cfg Config) string {
	names := slices.Clone(cfg.Defines)
	slices.Sort(names)
	input := fmt.Sprintf("%s %q %v %q", tc.identity, entry, cfg.Options, names)
	return filepath.Join(tc.cache, fmt.Sprintf("%x", sha256.Sum256([]byte(input))))
}

func artifact(key, digest string, cacheTest bool) Artifact {
	id := sha256.Sum256([]byte(filepath.Base(key) + digest))
	base := filepath.Join(filepath.Dir(key), fmt.Sprintf("%x", id))
	a := Artifact{
		Path: base + ".exe",
	}
	if cacheTest {
		a.TestMarker = base + ".pass"
	}

	return a
}

func reuse(key string, in *project.Input) (Artifact, bool) {
	data, err := os.ReadFile(key + ".deps")
	if err != nil {
		return Artifact{}, false
	}

	var deps dependencies
	if json.Unmarshal(data, &deps) != nil || !in.Unchanged(deps.Files, deps.Digest) {
		return Artifact{}, false
	}

	a := artifact(key, deps.Digest, deps.CacheTest)
	return a, exists(a.Path)
}

// Publish only complete records. The index is disposable, so racing builds
// may replace one another and a failed write just costs a later parse.
func remember(key string, g *project.Graph, cacheTest bool) {
	deps := dependencies{
		Digest:    g.Digest,
		CacheTest: cacheTest,
	}
	for _, file := range g.Files {
		deps.Files = append(deps.Files, file.Path)
	}

	output, err := os.CreateTemp(filepath.Dir(key), "deps-*")
	if err != nil {
		return
	}

	defer os.Remove(output.Name())
	err = json.NewEncoder(output).Encode(deps)
	if closeErr := output.Close(); err == nil && closeErr == nil {
		os.Rename(output.Name(), key+".deps")
	}
}
