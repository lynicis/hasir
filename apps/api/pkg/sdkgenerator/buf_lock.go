package sdkgenerator

import (
	"crypto/sha3"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

type CachedModule struct {
	ModuleName string `json:"name" yaml:"name,omitempty" db:"module_name"`
	Commit     string `json:"commit" yaml:"commit" db:"commit_hash"`
	Digest     string `json:"digest" yaml:"digest" db:"digest"`
}

type lockEntry struct {
	Remote       string `yaml:"remote,omitempty"`
	Owner        string `yaml:"owner,omitempty"`
	Repository   string `yaml:"repository,omitempty"`
	CachedModule `yaml:",inline"`
}

type bufLock struct {
	Version string      `yaml:"version"`
	Deps    []lockEntry `yaml:"deps"`
}

type moduleSet map[string]CachedModule

var (
	moduleNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]+)?/[A-Za-z0-9][A-Za-z0-9_-]*/[A-Za-z0-9][A-Za-z0-9_-]*$`)
	commitPattern     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	digestPattern     = regexp.MustCompile(`^(b5|shake256):[0-9a-f]{128}$`)
	errCorruptModule  = errors.New("cached module digest mismatch")
)

func (set moduleSet) add(m CachedModule, version string) error {
	if !moduleNamePattern.MatchString(m.ModuleName) || !commitPattern.MatchString(m.Commit) || !digestPattern.MatchString(m.Digest) ||
		(version == "v2") != strings.HasPrefix(m.Digest, "b5:") {
		return fmt.Errorf("invalid %s lock entry for %q", version, m.ModuleName)
	}
	if prior, ok := set[m.ModuleName]; ok && prior != m {
		return fmt.Errorf("conflicting pins for %s", m.ModuleName)
	}
	set[m.ModuleName] = m
	return nil
}

func readLock(dir string) (moduleSet, error) {
	data, err := os.ReadFile(filepath.Join(dir, "buf.lock"))
	if err != nil {
		return nil, err
	}
	var lock bufLock
	if err := yaml.Unmarshal(data, &lock); err != nil {
		return nil, fmt.Errorf("parse buf.lock: %w", err)
	}
	set := make(moduleSet, len(lock.Deps))
	for _, entry := range lock.Deps {
		if lock.Version != "v2" {
			entry.ModuleName = entry.Remote + "/" + entry.Owner + "/" + entry.Repository
		}
		if err := set.add(entry.CachedModule, lock.Version); err != nil {
			return nil, err
		}
	}
	return set, nil
}

func (set moduleSet) writeLock(dir, version string) error {
	lock := bufLock{Version: version}
	for _, name := range slices.Sorted(maps.Keys(set)) {
		entry := lockEntry{CachedModule: set[name]}
		if version != "v2" {
			parts := strings.Split(name, "/")
			entry.Remote, entry.Owner, entry.Repository = parts[0], parts[1], parts[2]
			entry.ModuleName = ""
		}
		lock.Deps = append(lock.Deps, entry)
	}
	data, err := yaml.MarshalWithOptions(lock, yaml.IndentSequence(true))
	if err != nil {
		return err
	}
	// A failed update may have left a partial lock. Never follow checkout symlinks.
	path := filepath.Join(dir, "buf.lock")
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (m CachedModule) dir(root string) string {
	kind, _, _ := strings.Cut(m.Digest, ":")
	return filepath.Join(root, "v3", "modules", kind, m.ModuleName, m.Commit)
}

func shake(data []byte) string {
	return fmt.Sprintf("%x", sha3.SumSHAKE256(data, 64))
}

// Buf v3 stores unpacked files, not a digest marker. Hash the sorted CAS manifest
// and, for b5, the module's original direct dependency digests (not the workspace pins).
func (m CachedModule) verify(root string) ([]CachedModule, error) {
	dir := m.dir(root)
	data, err := os.ReadFile(filepath.Join(dir, "module.yaml"))
	if err != nil {
		return nil, err
	}
	var meta struct {
		Version string         `yaml:"version"`
		Files   string         `yaml:"files_dir"`
		Config  string         `yaml:"v1_buf_yaml_file"`
		Lock    string         `yaml:"v1_buf_lock_file"`
		Deps    []CachedModule `yaml:"deps"`
	}
	if err := yaml.Unmarshal(data, &meta); err != nil || meta.Version != "v1" || meta.Files != "files" {
		return nil, errCorruptModule
	}
	files := make(map[string]string)
	err = fs.WalkDir(os.DirFS(filepath.Join(dir, meta.Files)), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return errCorruptModule
		}
		files[path] = filepath.Join(meta.Files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	legacy := strings.HasPrefix(m.Digest, "shake256:")
	if legacy {
		for _, path := range []string{meta.Config, meta.Lock} {
			if path != "" {
				if !fs.ValidPath(path) {
					return nil, errCorruptModule
				}
				files[filepath.Base(path)] = path
			}
		}
	}
	var manifest strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		content, err := os.ReadFile(filepath.Join(dir, files[name]))
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&manifest, "shake256:%s  %s\n", shake(content), name)
	}
	digest := "shake256:" + shake([]byte(manifest.String()))
	if !legacy {
		digests := []string{digest}
		for _, dep := range meta.Deps {
			digests = append(digests, dep.Digest)
		}
		slices.Sort(digests[1:])
		digest = "b5:" + shake([]byte(strings.Join(digests, "\n")))
	}
	if digest != m.Digest {
		return nil, errCorruptModule
	}
	return meta.Deps, nil
}

type moduleGraph map[string][]CachedModule

func (set moduleSet) graph(root string, output []byte) (moduleGraph, error) {
	var nodes []struct {
		Name string         `json:"name"`
		Deps []CachedModule `json:"deps"`
	}
	if err := json.Unmarshal(output, &nodes); err != nil {
		return nil, fmt.Errorf("parse buf dep graph: %w", err)
	}
	graph := make(moduleGraph)
	for _, node := range nodes {
		graph[node.Name] = node.Deps
	}
	for name, module := range set {
		deps, err := module.verify(root)
		if err != nil {
			return nil, fmt.Errorf("verify %s: %w", name, err)
		}
		// Unused modules (including manual pre-caches) are omitted from dep graph.
		graph[name] = append(graph[name], deps...)
	}
	return graph, nil
}

func (graph moduleGraph) transitive(set moduleSet, name string) ([]CachedModule, error) {
	seen := map[string]bool{name: true}
	deps := []CachedModule{}
	queue := []string{name}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, dep := range graph[current] {
			if seen[dep.ModuleName] {
				continue
			}
			pin, ok := set[dep.ModuleName]
			if !ok {
				return nil, fmt.Errorf("missing transitive dependency %s in buf.lock", dep.ModuleName)
			}
			seen[dep.ModuleName] = true
			deps = append(deps, pin)
			queue = append(queue, dep.ModuleName)
		}
	}
	return deps, nil
}
