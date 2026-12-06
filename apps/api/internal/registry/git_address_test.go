package registry

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const gitAddressTestID = "10000000-0000-0000-0000-000000000001"

func TestParseGitHTTPPath(t *testing.T) {
	for _, tc := range []struct {
		path, address, endpoint string
	}{
		{"/git/" + gitAddressTestID + "/info/refs", gitAddressTestID, "info/refs"},
		{"/git/" + gitAddressTestID + ".git/git-upload-pack", gitAddressTestID + ".git", "git-upload-pack"},
		{"/git/acme--2/payments.git/git-receive-pack", "acme--2/payments.git", "git-receive-pack"},
	} {
		address, endpoint, err := parseGitHTTPPath(tc.path)
		require.NoError(t, err, tc.path)
		assert.Equal(t, tc.address, address)
		assert.Equal(t, tc.endpoint, endpoint)
	}
	for _, path := range []string{
		"/git/acme/payments.git", "/git/acme/payments.git/info/refs/extra", "/git/acme/payments.git/HEAD", "/acme/payments.git/info/refs",
	} {
		_, _, err := parseGitHTTPPath(path)
		require.ErrorIs(t, err, errUnknownGitEndpoint, path)
	}
}

func TestResolveGitPath(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	lookup := NewMockRepository(gomock.NewController(t))
	want := filepath.Join(root, gitAddressTestID)
	for _, raw := range []string{gitAddressTestID, gitAddressTestID + ".git"} {
		got, err := resolveGitPath(ctx, root, raw, lookup)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	lookup.EXPECT().GetRepositoryBySlug(ctx, "acme--2", "payments").Return(&RepositoryDTO{Id: gitAddressTestID}, nil)
	got, err := resolveGitPath(ctx, root, "acme--2/payments.git", lookup)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	for _, raw := range []string{
		"", "acme/payments", "acme/payments.git/extra", "acme//payments.git", "acme/.git", "/payments.git",
		"Acme/payments.git", "acme--1/payments.git", "acme/payments--02.git", "acme/payments.git.git", "git-upload-pack", "info/refs",
		"acme/../payments.git", "acme%2Fpayments.git", "acme/repo name.git", "acme/abcdefghijklmnopqrstuvwxyz0123456789abcdefgh.git",
	} {
		got, err := resolveGitPath(ctx, root, raw, lookup)
		require.ErrorIs(t, err, errInvalidGitAddress, raw)
		assert.Empty(t, got)
	}

	unavailable := errors.New("repository unavailable")
	lookup.EXPECT().GetRepositoryBySlug(ctx, "other", "payments").Return(nil, unavailable)
	got, err = resolveGitPath(ctx, root, "other/payments.git", lookup)
	require.ErrorIs(t, err, unavailable)
	assert.Empty(t, got)
	lookup.EXPECT().GetRepositoryBySlug(ctx, "acme", "invalid").Return(&RepositoryDTO{Id: "invalid"}, nil)
	got, err = resolveGitPath(ctx, root, "acme/invalid.git", lookup)
	require.ErrorIs(t, err, errInvalidGitAddress)
	assert.Empty(t, got)
}
