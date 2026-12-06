package registry

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"hasir/api/internal/resourceslug"
)

const (
	gitInfoRefs    = "info/refs"
	gitUploadPack  = "git-upload-pack"
	gitReceivePack = "git-receive-pack"
)

var (
	errInvalidGitAddress  = errors.New("invalid repository address")
	errUnknownGitEndpoint = errors.New("unknown Git endpoint")
)

func parseGitHTTPPath(path string) (address, endpoint string, err error) {
	target, ok := strings.CutPrefix(path, "/git/")
	if ok {
		for _, endpoint := range []string{gitInfoRefs, gitUploadPack, gitReceivePack} {
			if address, ok := strings.CutSuffix(target, "/"+endpoint); ok {
				return address, endpoint, nil
			}
		}
	}
	return "", "", errUnknownGitEndpoint
}

func resolveGitPath(ctx context.Context, root, address string, repositories Repository) (string, error) {
	id := strings.TrimSuffix(address, ".git")
	if parent, repository, readable := strings.Cut(address, "/"); readable {
		slug, hasSuffix := strings.CutSuffix(repository, ".git")
		if !hasSuffix || !resourceslug.Valid(parent) || !resourceslug.Valid(slug) {
			return "", errInvalidGitAddress
		}
		repo, err := repositories.GetRepositoryBySlug(ctx, parent, slug)
		if err != nil {
			return "", err
		}
		id = repo.Id
	}
	if !resourceslug.IsUUID(id) {
		return "", errInvalidGitAddress
	}
	return filepath.Join(root, id), nil
}
