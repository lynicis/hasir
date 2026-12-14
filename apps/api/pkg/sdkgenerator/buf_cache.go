package sdkgenerator

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"hasir/api/pkg/config"
)

type CachedModuleRecord struct {
	Id           string `db:"id"`
	RepositoryId string `db:"repository_id"`
	CachedModule
	Ref            string         `db:"ref"`
	TransitiveDeps []CachedModule `db:"transitive_deps"`
	Source         string         `db:"source"`
	Status         string         `db:"status"`
	ErrorMessage   *string        `db:"error_message"`
	LastSyncedAt   *time.Time     `db:"last_synced_at"`
}

type BufCacheStore interface {
	ListCachedPackages(ctx context.Context, repo string) ([]CachedModuleRecord, error)
	FindOrgSeedPackage(ctx context.Context, org, repo, name, ref string) (*CachedModuleRecord, error)
	UpsertCachedPackage(ctx context.Context, record CachedModuleRecord) (*CachedModuleRecord, error)
}

type BufCache struct {
	store   BufCacheStore
	runner  CommandRunner
	cfg     config.SdkGenerationConfig
	plugins *PluginResolver
	updates singleflight.Group
}

func NewBufCache(store BufCacheStore, runner CommandRunner, cfg config.SdkGenerationConfig) *BufCache {
	return &BufCache{store: store, runner: runner, cfg: cfg, plugins: NewPluginResolver(cfg)}
}

func (c *BufCache) environment(ctx context.Context, org string) (context.Context, string, error) {
	if !filepath.IsLocal(org) || filepath.Base(org) != org || org == "." {
		return nil, "", fmt.Errorf("invalid cache organization %q", org)
	}
	root, err := filepath.Abs(filepath.Join(c.cfg.GetCachePath(), org))
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, "", fmt.Errorf("create buf cache: %w", err)
	}
	ctx = WithEnv(ctx, "BUF_CACHE_DIR="+root)
	if c.cfg.BufToken != "" {
		ctx = WithEnv(ctx, "BUF_TOKEN="+c.cfg.BufToken)
	}
	return ctx, root, nil
}

type bufWorkspaceDeps struct {
	dir     string
	version string
	refs    []string
}

func workspaceDeps(dir string) (bufWorkspaceDeps, error) {
	for _, name := range []string{"buf.yaml", "buf.lock"} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return bufWorkspaceDeps{}, err
		}
		if err == nil && !info.Mode().IsRegular() {
			return bufWorkspaceDeps{}, fmt.Errorf("%s must be a regular file", name)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "buf.yaml"))
	if err != nil {
		return bufWorkspaceDeps{}, err
	}
	var cfg BufYaml
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return bufWorkspaceDeps{}, fmt.Errorf("parse buf.yaml: %w", err)
	}
	slices.Sort(cfg.Deps)
	return bufWorkspaceDeps{dir, cfg.Version, cfg.Deps}, nil
}

func splitModuleRef(value string) (string, string) {
	// A registry may have a port, and a label can itself contain slashes.
	if slash := strings.IndexByte(value, '/'); slash >= 0 {
		if i := strings.IndexByte(value[slash:], ':'); i >= 0 {
			return value[:slash+i], value[slash+i+1:]
		}
	}
	return value, ""
}

func (c *BufCache) generate(ctx context.Context, input GeneratorInput, ws BufWorkspace, template string) error {
	ctx, root, err := c.environment(ctx, input.OrganizationId)
	if err != nil {
		return err
	}
	dirs := ws.ModuleDirs
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	var committed []bufWorkspaceDeps
	for _, dir := range dirs {
		deps, err := workspaceDeps(filepath.Join(ws.Dir, dir))
		if err != nil {
			return err
		}
		if fileExists(filepath.Join(deps.dir, "buf.lock")) {
			if c.cfg.OfflineMode {
				set, err := readLock(deps.dir)
				if err != nil {
					return err
				}
				if err := set.verify(root, deps.refs, false); err != nil {
					return err
				}
			}
			if len(deps.refs) > 0 {
				committed = append(committed, deps)
			}
		} else if len(deps.refs) > 0 {
			if err := c.resolve(ctx, root, input.OrganizationId, input.RepositoryId, deps); err != nil {
				return err
			}
		}
	}
	if _, err := c.runner.Run(ctx, c.cfg.GetBufBinaryPath(), []string{"generate", "--template", template}, ws.Dir); err != nil {
		return fmt.Errorf("buf generate failed: %w", err)
	}
	for _, deps := range committed {
		records, err := c.readRecords(ctx, root, deps)
		if err != nil {
			return err
		}
		existing, err := c.store.ListCachedPackages(ctx, input.RepositoryId)
		if err != nil {
			return err
		}
		for _, row := range records {
			// Generating docs from a synthesized lock must not extend the TTL of a stale or seeded pin.
			if matchingPin(existing, row) != nil {
				continue
			}
			row.RepositoryId = input.RepositoryId
			if _, err := c.store.UpsertCachedPackage(ctx, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (set moduleSet) verify(root string, refs []string, repair bool) error {
	for _, ref := range refs {
		name, _ := splitModuleRef(ref)
		if _, ok := set[name]; !ok {
			return fmt.Errorf("uncached BSR module %s", ref)
		}
	}
	var failures []error
	for _, module := range set {
		deps, err := module.verify(root)
		if err != nil {
			// Buf won't overwrite a corrupt v3 entry. Evict all damaged DB pins
			// before the single dep update, never entries from a checkout's lock.
			if repair && (errors.Is(err, errCorruptModule) || errors.Is(err, fs.ErrNotExist)) {
				if err := os.RemoveAll(module.dir(root)); err != nil {
					return err
				}
			}
			failures = append(failures, fmt.Errorf("uncached BSR module %s: %w", module.ModuleName, err))
			continue
		}
		for _, dep := range deps {
			if _, ok := set[dep.ModuleName]; !ok {
				failures = append(failures, fmt.Errorf("uncached BSR module %s", dep.ModuleName))
			}
		}
	}
	return errors.Join(failures...)
}

func matchingPin(rows []CachedModuleRecord, pin CachedModuleRecord) *CachedModuleRecord {
	for i, row := range rows {
		if row.Status == "cached" && row.Ref == pin.Ref && row.CachedModule == pin.CachedModule &&
			slices.Equal(row.TransitiveDeps, pin.TransitiveDeps) {
			return &rows[i]
		}
	}
	return nil
}

func (c *BufCache) fresh(row CachedModuleRecord) bool {
	return row.LastSyncedAt != nil && time.Since(*row.LastSyncedAt) < c.cfg.GetCacheTtl()
}

func (c *BufCache) resolve(ctx context.Context, root, org, repo string, deps bufWorkspaceDeps) error {
	rows, err := c.store.ListCachedPackages(ctx, repo)
	if err != nil {
		return err
	}
	pins := make(moduleSet)
	var seeds []CachedModuleRecord
	var miss error
	fresh := true
	for _, value := range deps.refs {
		name, ref := splitModuleRef(value)
		i := slices.IndexFunc(rows, func(r CachedModuleRecord) bool {
			return r.ModuleName == name && r.Ref == ref && r.Status == "cached"
		})
		var row CachedModuleRecord
		if i >= 0 {
			row = rows[i]
		} else {
			seed, err := c.store.FindOrgSeedPackage(ctx, org, repo, name, ref)
			if err != nil {
				return err
			}
			if seed == nil || (!c.cfg.OfflineMode && !c.fresh(*seed)) {
				miss = fmt.Errorf("uncached BSR module %s", value)
				break
			}
			row = *seed
			row.Id, row.RepositoryId, row.Source = "", repo, "seeded"
			seeds = append(seeds, row)
		}
		fresh = fresh && c.fresh(row)
		for _, m := range append([]CachedModule{row.CachedModule}, row.TransitiveDeps...) {
			if miss = pins.add(m, deps.version); miss != nil {
				break
			}
		}
		if miss != nil {
			break
		}
	}
	if miss == nil {
		miss = pins.verify(root, deps.refs, !c.cfg.OfflineMode)
	}
	if c.cfg.OfflineMode && miss != nil {
		return fmt.Errorf("offline generation: %w", miss)
	}
	if !c.cfg.OfflineMode && (miss != nil || !fresh) {
		records, err := c.refresh(ctx, root, deps)
		if err == nil {
			for _, row := range records {
				row.RepositoryId = repo
				if _, err := c.store.UpsertCachedPackage(ctx, row); err != nil {
					return err
				}
			}
			return nil
		}
		if miss != nil {
			return fmt.Errorf("%v: %w", miss, err)
		}
		if ctx.Err() != nil || !networkFailure(err) {
			return err
		}
		zap.L().Warn("BSR unavailable; using verified stale cache", zap.String("repositoryId", repo), zap.Error(err))
	}
	for _, row := range seeds {
		if _, err := c.store.UpsertCachedPackage(ctx, row); err != nil {
			return err
		}
	}
	return pins.writeLock(deps.dir, deps.version)
}

func networkFailure(err error) bool {
	var network net.Error
	if errors.As(err, &network) {
		return true
	}
	// Buf CLI errors include the transport failure in stderr, not a Go net.Error.
	msg := strings.ToLower(err.Error())
	for _, text := range []string{"unavailable", "connection refused", "connection reset", "no such host", "network", "timeout", "deadline exceeded", "dial tcp"} {
		if strings.Contains(msg, text) {
			return true
		}
	}
	return false
}

func (c *BufCache) refresh(ctx context.Context, root string, deps bufWorkspaceDeps) ([]CachedModuleRecord, error) {
	key := root + "\x00" + deps.version + "\x00" + strings.Join(deps.refs, "\x00")
	result, err, _ := c.updates.Do(key, func() (any, error) {
		if _, err := c.runner.Run(ctx, c.cfg.GetBufBinaryPath(), []string{"dep", "update"}, deps.dir); err != nil {
			return nil, fmt.Errorf("buf dep update: %w", err)
		}
		return c.readRecords(ctx, root, deps)
	})
	if err != nil {
		return nil, err
	}
	rows := result.([]CachedModuleRecord)
	// Only the leading job had buf dep update write its checkout's lock.
	if !fileExists(filepath.Join(deps.dir, "buf.lock")) {
		pins := make(moduleSet)
		for _, row := range rows {
			pins[row.ModuleName] = row.CachedModule
			for _, dep := range row.TransitiveDeps {
				pins[dep.ModuleName] = dep
			}
		}
		if err := pins.writeLock(deps.dir, deps.version); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (c *BufCache) readRecords(ctx context.Context, root string, deps bufWorkspaceDeps) ([]CachedModuleRecord, error) {
	pins, err := readLock(deps.dir)
	if err != nil {
		return nil, err
	}
	data, err := c.runner.Run(ctx, c.cfg.GetBufBinaryPath(), []string{"dep", "graph", "--format", "json"}, deps.dir)
	if err != nil {
		return nil, fmt.Errorf("buf dep graph: %w", err)
	}
	graph, err := pins.graph(root, data)
	if err != nil {
		return nil, err
	}
	var rows []CachedModuleRecord
	now := time.Now().UTC()
	for _, value := range deps.refs {
		name, ref := splitModuleRef(value)
		m, ok := pins[name]
		if !ok {
			return nil, fmt.Errorf("missing %s in buf.lock", value)
		}
		transitive, err := graph.transitive(pins, name)
		if err != nil {
			return nil, err
		}
		rows = append(rows, CachedModuleRecord{CachedModule: m, Ref: ref, TransitiveDeps: transitive,
			Source: "auto", Status: "cached", LastSyncedAt: &now})
	}
	return rows, nil
}

func (c *BufCache) CachePackage(ctx context.Context, org, repo, name, ref string) (*CachedModuleRecord, error) {
	if c.cfg.OfflineMode {
		return nil, fmt.Errorf("cannot refresh %s while offline", name)
	}
	ctx, root, err := c.environment(ctx, org)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "hasir-buf-cache-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if ref != "" {
		name += ":" + ref
	}
	deps := bufWorkspaceDeps{dir, "v2", []string{name}}
	if err := GenerateBufYaml(dir, deps.refs); err != nil {
		return nil, err
	}
	// Buf rejects a module with no .proto files, even for dep update.
	if err := os.WriteFile(filepath.Join(dir, "cache.proto"), []byte(`syntax = "proto3";`), 0o600); err != nil {
		return nil, err
	}
	rows, err := c.refresh(ctx, root, deps)
	if err != nil {
		return nil, err
	}
	row := rows[0]
	row.RepositoryId, row.Source = repo, "manual"
	existing, err := c.store.ListCachedPackages(ctx, repo)
	if err != nil {
		return nil, err
	}
	if prior := matchingPin(existing, row); prior != nil && prior.Source == row.Source && c.fresh(*prior) {
		return prior, nil
	}
	return c.store.UpsertCachedPackage(ctx, row)
}
