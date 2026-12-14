package sdkgenerator

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"go.uber.org/zap"

	"hasir/api/pkg/config"
)

type PluginChecksumManifest map[string]struct {
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
}

type PluginResolver struct {
	mode     string
	offline  bool
	manifest PluginChecksumManifest
	loadErr  error
	hashes   sync.Map
}

func NewPluginResolver(cfg config.SdkGenerationConfig) *PluginResolver {
	r := &PluginResolver{mode: cfg.GetPluginMode(), offline: cfg.OfflineMode}
	if r.mode != "remote" {
		data, err := os.ReadFile(cfg.GetPluginChecksumsPath())
		if err == nil {
			err = json.Unmarshal(data, &r.manifest)
		}
		r.loadErr = err
	}
	return r
}

type binaryHash struct {
	info os.FileInfo
	sum  string
}

func (r *PluginResolver) checksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if cached, ok := r.hashes.Load(path); ok {
		prev := cached.(binaryHash)
		if os.SameFile(info, prev.info) && info.Size() == prev.info.Size() && info.ModTime().Equal(prev.info.ModTime()) {
			return prev.sum, nil
		}
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	r.hashes.Store(path, binaryHash{info, sum})
	return sum, nil
}

func (r *PluginResolver) Resolve(p BufGenPlugin) (BufGenPlugin, error) {
	if r == nil {
		return p, nil
	}
	switch r.mode {
	case "remote":
		if r.offline {
			return p, fmt.Errorf("remote plugin %s cannot run offline", p.Remote)
		}
		return p, nil
	case "auto", "local":
	default:
		return p, fmt.Errorf("invalid plugin mode %q", r.mode)
	}

	name := p.LocalBinary
	expected := r.manifest[name].SHA256
	path, err := exec.LookPath(name)
	var actual string
	if err == nil {
		switch {
		case r.loadErr != nil:
			err = fmt.Errorf("load checksum manifest: %w", r.loadErr)
		case expected == "":
			err = fmt.Errorf("missing checksum in manifest")
		default:
			actual, err = r.checksum(path)
			if err == nil && !strings.EqualFold(expected, actual) {
				err = fmt.Errorf("SHA-256 checksum mismatch")
			}
		}
	}
	if err != nil {
		if r.offline || r.mode == "local" {
			return p, fmt.Errorf("cannot verify local plugin %s: %w", name, err)
		}
		zap.L().Warn("local plugin verification failed; using remote plugin", zap.String("binary", name),
			zap.String("expected", expected), zap.String("actual", actual), zap.Error(err))
		return p, nil
	}

	p.Remote = ""
	p.Strategy = "all"
	if name == "protoc" {
		p.ProtocBuiltin, p.ProtocPath = p.PluginKey, path
	} else {
		p.Local = []string{path}
	}
	return p, nil
}
