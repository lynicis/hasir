package registry

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	gproto "google.golang.org/protobuf/proto"

	"hasir/api/pkg/authorization"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

func TestServiceRecentCommit(t *testing.T) {
	want := &registryv1.Commit{Id: "abc123", Message: "Add orders API", User: &registryv1.Commit_User{Username: "Author"}}
	gitErr := errors.New("repository has no HEAD")
	for _, tc := range []struct {
		name       string
		memberErr  error
		gitErr     error
		wantCommit *registryv1.Commit
	}{
		{name: "returns latest commit metadata", wantCommit: want},
		{name: "denies non-members", memberErr: authorization.ErrMemberNotFound},
		{name: "propagates Git error", gitErr: gitErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockRepository(ctrl)
			roles := authorization.NewMockMemberRoleChecker(ctrl)
			svc := &service{repository: repo, orgRepo: roles}
			ctx := testAuthInterceptor("user")
			path := filepath.Join(t.TempDir(), "orders.git")

			repo.EXPECT().GetRepositoryById(ctx, "orders").Return(&RepositoryDTO{OrganizationId: "org", Path: path}, nil)
			roles.EXPECT().GetMemberRole(ctx, "org", "user").Return(authorization.MemberRoleReader, tc.memberErr)
			if tc.memberErr == nil {
				repo.EXPECT().GetRecentCommit(ctx, path).Return(tc.wantCommit, tc.gitErr)
			}

			commit, err := svc.GetRecentCommit(ctx, &registryv1.GetRecentCommitRequest{RepositoryId: "orders"})
			switch {
			case tc.memberErr != nil:
				require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
				require.Nil(t, commit)
			case tc.gitErr != nil:
				require.ErrorIs(t, err, tc.gitErr)
				require.Nil(t, commit)
			default:
				require.NoError(t, err)
				require.True(t, gproto.Equal(tc.wantCommit, commit), "got %v, want %v", commit, tc.wantCommit)
			}
		})
	}
}

func TestServiceSSHAccess(t *testing.T) {
	lookupErr := errors.New("repository lookup failed")
	for _, tc := range []struct {
		name       string
		operation  SshOperation
		role       string
		lookupErr  error
		memberErr  error
		wantAccess bool
		wantError  string
	}{
		{name: "cannot resolve repository", operation: SshOperationRead, lookupErr: lookupErr},
		{name: "outsider denied read", operation: SshOperationRead, memberErr: authorization.ErrMemberNotFound},
		{name: "reader may read", operation: SshOperationRead, role: authorization.MemberRoleReader, wantAccess: true},
		{name: "reader denied write", operation: SshOperationWrite, role: authorization.MemberRoleReader},
		{name: "author may write", operation: SshOperationWrite, role: authorization.MemberRoleAuthor, wantAccess: true},
		{name: "owner may write", operation: SshOperationWrite, role: authorization.MemberRoleOwner, wantAccess: true},
		{name: "unsupported operation rejected", operation: "unknown", role: authorization.MemberRoleOwner, wantError: "unknown SSH operation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockRepository(ctrl)
			roles := authorization.NewMockMemberRoleChecker(ctrl)
			svc := &service{repository: repo, orgRepo: roles}
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "orders")
			if tc.lookupErr != nil {
				repo.EXPECT().GetRepositoryById(ctx, "orders").Return(nil, tc.lookupErr)
			} else {
				repo.EXPECT().GetRepositoryById(ctx, "orders").Return(&RepositoryDTO{OrganizationId: "org"}, nil)
				roles.EXPECT().GetMemberRole(ctx, "org", "user").Return(tc.role, tc.memberErr)
			}

			allowed, err := svc.ValidateSshAccess(ctx, "user", path, tc.operation)
			require.Equal(t, tc.wantAccess, allowed)
			switch {
			case tc.lookupErr != nil:
				require.ErrorIs(t, err, tc.lookupErr)
			case tc.wantError != "":
				require.EqualError(t, err, tc.wantError)
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestServiceHasProtoFiles(t *testing.T) {
	gitErr := errors.New("commit unavailable")
	for _, tc := range []struct {
		name     string
		revision string
		wantRef  string
		tree     string
		err      error
		want     bool
	}{
		{name: "nested proto in requested commit", revision: "abc123", wantRef: "abc123", tree: "README.md\napi/orders.proto\n", want: true},
		{name: "only vendored protos at HEAD", wantRef: "HEAD", tree: "README.md\nvendor/dep.proto\n"},
		{name: "tree scan failure", revision: "abc123", wantRef: "abc123", err: gitErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			path := t.TempDir()
			runner := &sdkgenerator.MockCommandRunner{
				RunFunc: func(ctx context.Context, name string, args []string, dir string) ([]byte, error) {
					require.Equal(t, "git", name)
					require.Equal(t, []string{"ls-tree", "-r", "--name-only", tc.wantRef}, args)
					require.Equal(t, path, dir)
					return []byte(tc.tree), tc.err
				},
			}
			svc := &service{runner: runner}

			found, err := svc.HasProtoFiles(ctx, path, tc.revision)
			require.Len(t, runner.Calls, 1)
			require.Equal(t, tc.want, found)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.ErrorContains(t, err, "git ls-tree failed")
			} else {
				require.NoError(t, err)
			}
		})
	}
}
