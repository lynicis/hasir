package registry

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/goccy/go-json"
	"go.uber.org/zap"

	"hasir/api/pkg/sdkgenerator"
)

func (s *service) checkoutCommitToTempDir(ctx context.Context, repoPath, commitHash string) (string, error) {
	tempDir, err := os.MkdirTemp("", "hasir-sdk-gen-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}

	err = s.commandRunner().Pipe(
		ctx,
		"git", []string{"archive", "--format=tar", commitHash}, repoPath,
		"tar", []string{"-xf", "-", "-C", tempDir}, "",
	)
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return "", err
	}

	return tempDir, nil
}

func (s *service) commitSdkToRepo(ctx context.Context, orgId, repoId, commitHash string, sdk SDK) error {
	generator, err := s.sdkRegistry.Get(sdkgenerator.SDK(sdk))
	if err != nil {
		return fmt.Errorf("unsupported SDK type: %s", sdk)
	}
	sdkDirName := generator.DirName()
	sdkRepoPath := filepath.Join(s.sdkPath, orgId, repoId, commitHash, sdkDirName)
	absSdkRepoPath, err := filepath.Abs(sdkRepoPath)
	if err != nil {
		return fmt.Errorf("failed to get absolute SDK repo path: %w", err)
	}

	runner := s.commandRunner()

	if _, err = os.Stat(filepath.Join(absSdkRepoPath, ".git")); os.IsNotExist(err) {
		if output, err := runner.RunCombined(ctx, "git", []string{"init"}, absSdkRepoPath); err != nil {
			return fmt.Errorf("failed to init git repo: %w: %s", err, string(output))
		}

		configCmds := [][]string{
			{"config", "user.email", "sdk@hasir.dev"},
			{"config", "user.name", "Hasir SDK Generator"},
		}
		for _, args := range configCmds {
			if output, err := runner.RunCombined(ctx, "git", args, absSdkRepoPath); err != nil {
				return fmt.Errorf("failed to configure git: %w: %s", err, string(output))
			}
		}

		zap.L().Info("initialized SDK git repository",
			zap.String("path", absSdkRepoPath))
	}

	if output, err := runner.RunCombined(ctx, "git", []string{"add", "-A"}, absSdkRepoPath); err != nil {
		return fmt.Errorf("failed to git add: %w: %s", err, string(output))
	}

	statusOutput, err := runner.Run(ctx, "git", []string{"status", "--porcelain"}, absSdkRepoPath)
	if err != nil {
		return fmt.Errorf("failed to check git status: %w", err)
	}

	if len(strings.TrimSpace(string(statusOutput))) == 0 {
		zap.L().Debug("no changes to commit in SDK repo",
			zap.String("repoId", repoId),
			zap.String("sdk", string(sdk)))
		return nil
	}

	commitMsg := fmt.Sprintf("SDK generated from commit %s", commitHash)
	if output, err := runner.RunCombined(ctx, "git", []string{"commit", "-m", commitMsg}, absSdkRepoPath); err != nil {
		return fmt.Errorf("failed to git commit: %w: %s", err, string(output))
	}

	if output, err := runner.RunCombined(ctx, "git", []string{"tag", "-f", commitHash}, absSdkRepoPath); err != nil {
		return fmt.Errorf("failed to git tag: %w: %s", err, string(output))
	}

	zap.L().Info("SDK committed to git repository",
		zap.String("repoId", repoId),
		zap.String("commitHash", commitHash),
		zap.String("sdk", string(sdk)),
		zap.String("sdkRepoPath", absSdkRepoPath))

	return nil
}

func (s *service) installSdkDependencies(ctx context.Context, sdkRepoPath string, sdk SDK, organizationId, repositoryId, commitHash string) error {
	absSdkRepoPath, err := filepath.Abs(sdkRepoPath)
	if err != nil {
		return fmt.Errorf("failed to get absolute SDK repo path: %w", err)
	}

	sdkType := sdkgenerator.SDK(sdk)

	if sdkType.IsGo() {
		return s.installGoDependencies(ctx, absSdkRepoPath, organizationId, repositoryId, commitHash, sdkType.DirName())
	}

	if sdkType.IsJs() {
		return s.installJsDependencies(ctx, absSdkRepoPath)
	}

	return nil
}

func (s *service) installGoDependencies(ctx context.Context, sdkRepoPath string, organizationId, repositoryId, commitHash, sdkDirName string) error {
	runner := s.commandRunner()
	if s.cfg != nil {
		if path := s.cfg.SdkGeneration.GoModCachePath; path != "" {
			abs, err := filepath.Abs(path)
			if err != nil {
				return err
			}
			ctx = sdkgenerator.WithEnv(ctx, "GOMODCACHE="+abs)
		}
		if s.cfg.SdkGeneration.OfflineMode {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			ctx = sdkgenerator.WithEnv(ctx, "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOTOOLCHAIN=local")
		}
	}

	if _, err := os.Stat(filepath.Join(sdkRepoPath, "go.mod")); os.IsNotExist(err) {
		moduleBasePath := "localhost"
		if s.cfg != nil {
			moduleBasePath = s.cfg.SdkGeneration.GetModuleBasePath()
		}
		moduleName := fmt.Sprintf("%s/sdk/%s/%s/%s/%s", moduleBasePath, organizationId, repositoryId, commitHash, sdkDirName)
		if output, err := runner.RunCombined(ctx, "go", []string{"mod", "init", moduleName}, sdkRepoPath); err != nil {
			return fmt.Errorf("go mod init failed: %w: %s", err, string(output))
		}

		zap.L().Debug("go.mod initialized", zap.String("path", sdkRepoPath), zap.String("module", moduleName))
	}

	if output, err := runner.RunCombined(ctx, "go", []string{"mod", "tidy"}, sdkRepoPath); err != nil {
		return fmt.Errorf("go mod tidy failed: %w: %s", err, string(output))
	}

	zap.L().Info("Go dependencies installed", zap.String("path", sdkRepoPath))
	return nil
}

var nodeBuiltinModules = map[string]struct{}{
	"assert": {}, "async_hooks": {}, "buffer": {}, "child_process": {}, "cluster": {},
	"console": {}, "constants": {}, "crypto": {}, "dgram": {}, "diagnostics_channel": {},
	"dns": {}, "domain": {}, "events": {}, "fs": {}, "http": {}, "http2": {}, "https": {},
	"inspector": {}, "module": {}, "net": {}, "os": {}, "path": {}, "perf_hooks": {},
	"process": {}, "punycode": {}, "querystring": {}, "readline": {}, "repl": {},
	"sqlite": {}, "stream": {}, "string_decoder": {}, "sys": {}, "test": {}, "timers": {},
	"tls": {}, "trace_events": {}, "tty": {}, "url": {}, "util": {}, "v8": {}, "vm": {},
	"wasi": {}, "worker_threads": {}, "zlib": {},
}

var jsSourceExtensions = map[string]struct{}{
	".js": {}, ".mjs": {}, ".cjs": {},
	".ts": {}, ".mts": {}, ".cts": {},
	".jsx": {}, ".tsx": {},
}

type jsTokenKind uint8

const (
	jsTokOther jsTokenKind = iota
	jsTokIdent
	jsTokString
	jsTokDot
	jsTokLParen
)

type jsToken struct {
	kind  jsTokenKind
	value string
}

func tokenizeJs(src []byte) []jsToken {
	var tokens []jsToken
	for i := 0; i < len(src); {
		b := src[i]
		if unicode.IsSpace(rune(b)) {
			i++
			continue
		}
		if b == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
					i++
				}
				if i+1 < len(src) {
					i += 2
				}
				continue
			}
		}
		if b == '"' || b == '\'' {
			quote := b
			i++
			start := i
			var buf strings.Builder
			escaped := false
			closed := false
			for i < len(src) {
				c := src[i]
				if escaped {
					buf.WriteByte(c)
					escaped = false
					i++
					continue
				}
				if c == '\\' {
					if buf.Len() == 0 && i > start {
						buf.Write(src[start:i])
					}
					escaped = true
					i++
					continue
				}
				if c == quote {
					closed = true
					break
				}
				if c == '\n' || c == '\r' {
					break
				}
				if buf.Len() > 0 {
					buf.WriteByte(c)
				}
				i++
			}
			val := string(src[start:i])
			if buf.Len() > 0 {
				val = buf.String()
			}
			if closed {
				i++
				tokens = append(tokens, jsToken{kind: jsTokString, value: val})
			}
			continue
		}
		if b == '`' {
			i++
			for i < len(src) {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == '`' {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, jsToken{kind: jsTokOther})
			continue
		}
		if isJsIdentStart(b) {
			start := i
			i++
			for i < len(src) && isJsIdentPart(src[i]) {
				i++
			}
			tokens = append(tokens, jsToken{kind: jsTokIdent, value: string(src[start:i])})
			continue
		}
		switch b {
		case '.':
			tokens = append(tokens, jsToken{kind: jsTokDot})
		case '(':
			tokens = append(tokens, jsToken{kind: jsTokLParen})
		default:
			tokens = append(tokens, jsToken{kind: jsTokOther})
		}
		i++
	}
	return tokens
}

func isJsIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$'
}

func isJsIdentPart(b byte) bool {
	return isJsIdentStart(b) || (b >= '0' && b <= '9')
}

func extractJsImportSpecifiers(src []byte) []string {
	tokens := tokenizeJs(src)
	var specs []string
	for i, tok := range tokens {
		if tok.kind != jsTokIdent {
			continue
		}
		if i > 0 && tokens[i-1].kind == jsTokDot {
			continue
		}
		switch tok.value {
		case "from":
			if i+1 < len(tokens) && tokens[i+1].kind == jsTokString {
				specs = append(specs, tokens[i+1].value)
			}
		case "import":
			if i+1 < len(tokens) && tokens[i+1].kind == jsTokString {
				specs = append(specs, tokens[i+1].value)
			} else if i+2 < len(tokens) && tokens[i+1].kind == jsTokLParen && tokens[i+2].kind == jsTokString {
				specs = append(specs, tokens[i+2].value)
			}
		case "require":
			if i+2 < len(tokens) && tokens[i+1].kind == jsTokLParen && tokens[i+2].kind == jsTokString {
				specs = append(specs, tokens[i+2].value)
			}
		}
	}
	return specs
}

func normalizeJsPackageName(spec string) (string, bool) {
	if spec == "" || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "#") || strings.ContainsRune(spec, ':') {
		return "", false
	}
	pkg := spec
	if strings.HasPrefix(spec, "@") {
		parts := strings.SplitN(spec, "/", 3)
		if len(parts) < 2 || parts[0] == "@" || parts[1] == "" {
			return "", false
		}
		pkg = parts[0] + "/" + parts[1]
	} else if idx := strings.IndexByte(spec, '/'); idx >= 0 {
		pkg = spec[:idx]
	}
	if _, builtin := nodeBuiltinModules[pkg]; builtin {
		return "", false
	}
	if !isValidNpmPackageName(pkg) {
		return "", false
	}
	return pkg, true
}

func isValidNpmPackageName(pkg string) bool {
	if pkg == "" || len(pkg) > 214 {
		return false
	}
	name := pkg
	if strings.HasPrefix(pkg, "@") {
		scope, rest, ok := strings.Cut(pkg[1:], "/")
		if !ok || !isValidNpmPackageSegment(scope) {
			return false
		}
		name = rest
	}
	return isValidNpmPackageSegment(name)
}

func isValidNpmPackageSegment(seg string) bool {
	if seg == "" {
		return false
	}
	first := seg[0]
	if (first < 'a' || first > 'z') && (first < '0' || first > '9') && first != '~' {
		return false
	}
	for i := 1; i < len(seg); i++ {
		b := seg[i]
		if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '-' && b != '_' && b != '.' && b != '~' {
			return false
		}
	}
	return true
}

func readDeclaredJsDependencies(rootFS fs.FS) (map[string]struct{}, error) {
	declared := make(map[string]struct{})
	data, err := fs.ReadFile(rootFS, "package.json")
	if err != nil {
		if os.IsNotExist(err) {
			return declared, nil
		}
		return nil, err
	}
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("failed to parse package.json: %w", err)
	}
	for _, group := range []map[string]string{pkg.Dependencies, pkg.DevDependencies, pkg.PeerDependencies, pkg.OptionalDependencies} {
		for dep := range group {
			declared[dep] = struct{}{}
		}
	}
	return declared, nil
}

func scanMissingJsDependencies(sdkRepoPath string) ([]string, error) {
	root, err := os.OpenRoot(sdkRepoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open SDK directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	rootFS := root.FS()
	declared, err := readDeclaredJsDependencies(rootFS)
	if err != nil {
		return nil, err
	}

	missing := make(map[string]struct{})
	err = fs.WalkDir(rootFS, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path == ".git" || path == "node_modules" || d.Name() == ".git" || d.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if _, ok := jsSourceExtensions[strings.ToLower(filepath.Ext(d.Name()))]; !ok {
			return nil
		}
		src, readErr := fs.ReadFile(rootFS, path)
		if readErr != nil {
			return readErr
		}
		for _, spec := range extractJsImportSpecifiers(src) {
			pkg, ok := normalizeJsPackageName(spec)
			if !ok {
				continue
			}
			if _, exists := declared[pkg]; !exists {
				missing[pkg] = struct{}{}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan JS imports: %w", err)
	}

	packages := make([]string, 0, len(missing))
	for pkg := range missing {
		packages = append(packages, pkg)
	}
	slices.Sort(packages)
	return packages, nil
}

func (s *service) installJsDependencies(ctx context.Context, sdkRepoPath string) error {
	runner := s.commandRunner()

	pkgJsonPath := filepath.Join(sdkRepoPath, "package.json")
	if _, err := os.Stat(pkgJsonPath); os.IsNotExist(err) {
		// #nosec G306 -- generated SDK package.json must be readable by pnpm/git
		if err := os.WriteFile(pkgJsonPath, []byte("{\"name\":\"sdk\",\"version\":\"1.0.0\",\"private\":true}\n"), 0o644); err != nil {
			return fmt.Errorf("failed to write package.json: %w", err)
		}
		zap.L().Debug("package.json initialized", zap.String("path", sdkRepoPath))
	}

	packages, err := scanMissingJsDependencies(sdkRepoPath)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		zap.L().Info("JS dependencies installed", zap.String("path", sdkRepoPath))
		return nil
	}

	ctx = sdkgenerator.WithEnv(ctx, "pnpm_config_update_notifier=false")
	if s.cfg != nil && s.cfg.SdkGeneration.NpmCachePath != "" {
		abs, err := filepath.Abs(s.cfg.SdkGeneration.NpmCachePath)
		if err != nil {
			return err
		}
		ctx = sdkgenerator.WithEnv(
			ctx,
			"pnpm_config_store_dir="+filepath.Join(abs, "store"),
			"pnpm_config_cache_dir="+filepath.Join(abs, "cache"),
		)
	}

	offline := s.cfg != nil && s.cfg.SdkGeneration.OfflineMode
	args := []string{"add"}
	if offline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		ctx = sdkgenerator.WithEnv(ctx, "pnpm_config_offline=true")
		args = append(args, "--offline", "--ignore-scripts")
	}
	args = append(args, packages...)

	if output, err := runner.RunCombined(ctx, "pnpm", args, sdkRepoPath); err != nil {
		return fmt.Errorf("pnpm add failed: %w: %s", err, string(output))
	}

	zap.L().Info("JS dependencies installed", zap.String("path", sdkRepoPath))
	return nil
}
