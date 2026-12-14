package registry

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/sdkgenerator"
)

func TestGitSSHAliases(t *testing.T) {
	root := t.TempDir()
	repoPath := filepath.Join(root, gitAddressTestID)
	source := t.TempDir()
	commit := initGitRepoWithProtoFile(t, source)
	_, err := sdkgenerator.NewDefaultCommandRunner().Run(t.Context(), "git", []string{"clone", "--bare", source, repoPath}, "")
	require.NoError(t, err)

	for _, tc := range []struct {
		command, address string
		operation        SshOperation
		readable         bool
	}{
		{"git-upload-pack", "/" + gitAddressTestID + ".git", SshOperationRead, false},
		{"git-receive-pack", "/acme/payments.git", SshOperationWrite, true},
	} {
		t.Run(tc.command, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			svc, repos := NewMockService(ctrl), NewMockRepository(ctrl)
			if tc.readable {
				repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(&RepositoryDTO{Id: gitAddressTestID}, nil)
			}
			svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", repoPath, tc.operation).Return(true, nil)
			if tc.operation == SshOperationWrite {
				svc.EXPECT().HasProtoFiles(gomock.Any(), repoPath, commit).Return(true, nil)
				svc.EXPECT().TriggerSdkGeneration(gomock.Any(), gitAddressTestID, commit).Return(nil)
			}
			h := NewGitSshHandler(svc, repos, root)
			session := &fakeSshSession{rawCmd: tc.command + " '" + tc.address + "'", ctx: newFakeSshContext()}
			called := false
			h.runner = gitStreamFunc(func(ctx context.Context, name string, args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) error {
				called = true
				assert.Same(t, session.ctx, ctx)
				assert.Equal(t, tc.command, name)
				assert.Equal(t, []string{repoPath}, args)
				assert.Equal(t, filepath.Dir(repoPath), dir)
				assert.Same(t, session, stdin)
				assert.Same(t, session, stdout)
				assert.Same(t, session.Stderr(), stderr)
				return nil
			})
			require.NoError(t, h.HandleSession(session, "member"))
			assert.True(t, called)
		})
	}
}

func TestGitSSHGenerationAfterPush(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, gitAddressTestID)
	source := t.TempDir()
	commit := initGitRepoWithProtoFile(t, source)
	_, err := sdkgenerator.NewDefaultCommandRunner().Run(t.Context(), "git", []string{"clone", "--bare", source, path}, "")
	require.NoError(t, err)
	failure := errors.New("temporarily unavailable")
	for _, tc := range []struct {
		name                        string
		receiveErr, scanErr, jobErr error
		hasProto                    bool
	}{
		{name: "failed receive never starts a scan", receiveErr: failure},
		{name: "failed scan does not enqueue", scanErr: failure},
		{name: "no protobuf files"},
		{name: "queue error does not undo a successful push", hasProto: true, jobErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			svc := NewMockService(ctrl)
			svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", path, SshOperationWrite).Return(true, nil)
			if tc.receiveErr == nil {
				svc.EXPECT().HasProtoFiles(gomock.Any(), path, commit).Return(tc.hasProto, tc.scanErr)
			}
			if tc.hasProto {
				svc.EXPECT().TriggerSdkGeneration(gomock.Any(), gitAddressTestID, commit).Return(tc.jobErr)
			}
			h := NewGitSshHandler(svc, NewMockRepository(ctrl), root)
			h.runner = gitStreamFunc(func(context.Context, string, []string, string, io.Reader, io.Writer, io.Writer) error {
				return tc.receiveErr
			})
			session := &fakeSshSession{rawCmd: "git-receive-pack '/" + gitAddressTestID + ".git'", ctx: newFakeSshContext()}
			require.ErrorIs(t, h.HandleSession(session, "member"), tc.receiveErr)
		})
	}
}

func TestGitSSHRepositoryUnavailable(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := NewMockService(ctrl)
	root := t.TempDir()
	path := filepath.Join(root, gitAddressTestID)
	h := NewGitSshHandler(svc, NewMockRepository(ctrl), root)
	session := &fakeSshSession{ctx: newFakeSshContext()}
	require.NoError(t, h.HandleSession(session, "member"))
	session.rawCmd = "git-receive-pack '/" + gitAddressTestID + ".git'"
	lookupErr := errors.New("role lookup unavailable")
	svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", path, SshOperationWrite).Return(false, lookupErr)
	require.ErrorIs(t, h.HandleSession(session, "member"), lookupErr)
	svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", path, SshOperationWrite).Return(true, nil).Times(2)
	require.ErrorContains(t, h.HandleSession(session, "member"), "repository not found")
	require.NoError(t, os.Mkdir(path, 0o700))
	require.ErrorContains(t, h.HandleSession(session, "member"), "not a git repository")
}

func TestGitSSHDeniesBeforeExecution(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc, repos := NewMockService(ctrl), NewMockRepository(ctrl)
	root := t.TempDir()
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "other", "payments").Return(nil, ErrRepositoryNotFound)
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(&RepositoryDTO{Id: gitAddressTestID}, nil)
	svc.EXPECT().ValidateSshAccess(gomock.Any(), "reader", filepath.Join(root, gitAddressTestID), SshOperationWrite).Return(false, nil)
	h := NewGitSshHandler(svc, repos, root)
	h.runner = gitStreamFunc(func(context.Context, string, []string, string, io.Reader, io.Writer, io.Writer) error {
		t.Fatal("rejected SSH input invoked Git")
		return nil
	})
	for _, command := range []string{"git-receive-pack '/other/payments.git'", "git-receive-pack '/acme/payments.git'"} {
		session := &fakeSshSession{rawCmd: command, ctx: newFakeSshContext()}
		require.EqualError(t, h.HandleSession(session, "reader"), "permission denied")
	}
	for _, command := range []string{
		"git-upload-pack '/acme/payments.git", `git-upload-pack '/acme/payments.git' ""`,
		"git-upload-pack '/acme/payments.git' extra", "git-upload-pack '/acme/payments'", "invalid-command '/acme/payments.git'",
		"git-upload-pack '/acme/payments.git' # extra",
	} {
		session := &fakeSshSession{rawCmd: command, ctx: newFakeSshContext()}
		require.Error(t, h.HandleSession(session, "reader"))
	}
}
