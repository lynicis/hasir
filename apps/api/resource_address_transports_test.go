package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	gossh "golang.org/x/crypto/ssh"

	"hasir/api/internal/organization"
	"hasir/api/internal/registry"
	"hasir/api/internal/user"
	"hasir/api/pkg/authorization"
	postgresOrganization "hasir/api/pkg/postgres/organization"
	postgresRegistry "hasir/api/pkg/postgres/registry"
	"hasir/api/pkg/proto"
)

func TestResourceAddressGitTransports(t *testing.T) {
	for _, binary := range []string{"git", "ssh"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not installed", binary)
		}
	}
	ctx := t.Context()
	pool := setupResourceAddressPool(t)
	orgRepo := postgresOrganization.NewOrganizationRepositoryWithPool(pool, nil)
	repoRepo := postgresRegistry.NewPgRepositoryWithPool(pool, nil)

	owner, reader, outsider := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, username, email, password) VALUES ($1, 'owner', 'owner@example.com', ''), ($2, 'reader', 'reader@example.com', ''), ($3, 'outsider', 'outsider@example.com', '')`, owner, reader, outsider)
	require.NoError(t, err)
	org := &organization.OrganizationDTO{Id: uuid.NewString(), Name: "Acme", CreatedBy: owner, Visibility: proto.VisibilityPrivate}
	require.NoError(t, orgRepo.CreateOrganization(ctx, org))
	require.Equal(t, "acme", org.Slug)
	for id, role := range map[string]organization.MemberRole{owner: organization.MemberRoleOwner, reader: organization.MemberRoleReader} {
		require.NoError(t, orgRepo.AddMember(ctx, &organization.OrganizationMemberDTO{
			Id: uuid.NewString(), OrganizationId: org.Id, UserId: id, Role: role, JoinedAt: time.Now(),
		}))
	}

	root := t.TempDir()
	repoID := uuid.NewString()
	barePath := filepath.Join(root, repoID)
	gitRun(t, "", nil, "init", "--bare", barePath)
	require.NoError(t, repoRepo.CreateRepository(ctx, &registry.RepositoryDTO{
		Id: repoID, Name: "Payments", CreatedBy: owner, OrganizationId: org.Id, Path: barePath, Visibility: proto.VisibilityPrivate,
	}))
	_, err = pool.Exec(ctx, `INSERT INTO sdk_preferences (id, repository_id, sdk, status) VALUES ($1, $2, 'GO_PROTOBUF', true)`, uuid.NewString(), repoID)
	require.NoError(t, err)

	ctrl := gomock.NewController(t)
	queue := registry.NewMockSdkGenerationQueue(ctrl)
	var triggered []*registry.SdkGenerationJobDTO
	queue.EXPECT().EnqueueSdkGenerationJobs(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, jobs []*registry.SdkGenerationJobDTO) error {
			triggered = append(triggered, jobs...)
			return nil
		}).AnyTimes()
	service := registry.NewService(repoRepo, authorization.NewOrgRepositoryAdapter(orgRepo), queue, nil)

	keys := map[string]string{"owner": owner, "reader": reader, "outsider": outsider}
	apiKeys := make(map[string]string, len(keys))
	keyPaths := make(map[string]string, len(keys))
	keyIDs := make(map[string]string, len(keys))
	for name, id := range keys {
		apiKeys[name] = name + "-api-key"
		path, publicKey := newGitKeyPair(t)
		keyPaths[name] = path
		keyIDs[publicKey] = id
	}
	userRepo := user.NewMockRepository(ctrl)
	for name, id := range keys {
		userRepo.EXPECT().GetUserByApiKey(gomock.Any(), apiKeys[name]).Return(&user.UserDTO{Id: id}, nil).AnyTimes()
	}

	mux := http.NewServeMux()
	mux.Handle("/git/", registry.NewGitHttpHandler(service, userRepo, repoRepo, root))
	httpServer := httptest.NewServer(mux)
	defer httpServer.Close()

	hostPath, _ := newGitKeyPair(t)
	signer, err := gossh.ParsePrivateKey([]byte(mustRead(t, hostPath)))
	require.NoError(t, err)
	sshServer := &gliderssh.Server{
		PublicKeyHandler: func(ctx gliderssh.Context, key gliderssh.PublicKey) bool {
			id, ok := keyIDs[strings.TrimSpace(string(gossh.MarshalAuthorizedKey(key)))]
			if ok {
				ctx.SetValue("userId", id)
			}
			return ok
		},
		Handler: func(session gliderssh.Session) {
			if err := registry.NewGitSshHandler(service, repoRepo, root).HandleSession(session, session.Context().Value("userId").(string)); err != nil {
				_, _ = fmt.Fprintln(session.Stderr(), err.Error())
				_ = session.Exit(1)
				return
			}
			_ = session.Exit(0)
		},
	}
	sshServer.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = sshServer.Serve(listener) }()
	defer func() { _ = sshServer.Close() }()
	sshPort := listener.Addr().(*net.TCPAddr).Port

	envFor := func(name string) []string {
		return []string{
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_TERMINAL_PROMPT=0",
			"GIT_SSH_COMMAND=ssh -i " + keyPaths[name] + " -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o IdentitiesOnly=yes -o BatchMode=yes",
		}
	}
	httpArgs := func(name string) []string {
		return []string{"-c", "http.extraHeader=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("git:"+apiKeys[name]))}
	}
	httpURL := func(alias string) string { return httpServer.URL + "/git/" + alias }
	sshURL := func(alias string) string { return fmt.Sprintf("ssh://git@127.0.0.1:%d/%s", sshPort, alias) }

	work := t.TempDir()
	gitRun(t, work, envFor("owner"), "init", "-b", "main")
	gitRun(t, work, envFor("owner"), "config", "user.email", "owner@example.com")
	gitRun(t, work, envFor("owner"), "config", "user.name", "Owner")
	require.NoError(t, os.WriteFile(filepath.Join(work, "payments.proto"), []byte("syntax = \"proto3\";\n"), 0o644))
	gitRun(t, work, envFor("owner"), "add", ".")
	gitRun(t, work, envFor("owner"), "commit", "-m", "initial")
	commit := strings.TrimSpace(gitRun(t, work, envFor("owner"), "rev-parse", "HEAD"))

	// Authorized writers push the commit through both readable aliases.
	gitRun(t, work, envFor("owner"), append(httpArgs("owner"), "push", httpURL("acme/payments.git"), "main:main")...)
	gitRun(t, work, envFor("owner"), "push", sshURL("acme/payments.git"), "main:main")

	// Repeating the identical ref update via UUID aliases leaves the repository unchanged.
	gitRun(t, work, envFor("owner"), append(httpArgs("owner"), "push", httpURL(repoID), "main:main")...)
	gitRun(t, work, envFor("owner"), "push", sshURL(repoID), "main:main")
	require.Equal(t, commit, strings.TrimSpace(gitRun(t, "", nil, "--git-dir", barePath, "rev-parse", "refs/heads/main")))

	// Clone equality across transports and aliases.
	clone := func(name, url string, extra ...string) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "clone")
		gitRun(t, "", envFor(name), append(extra, "clone", url, dir)...)
		return dir
	}
	httpClone := clone("owner", httpURL("acme/payments.git"), httpArgs("owner")...)
	sshClone := clone("owner", sshURL(repoID))
	for _, dir := range []string{httpClone, sshClone} {
		assert.Equal(t, commit, strings.TrimSpace(gitRun(t, dir, envFor("owner"), "rev-parse", "HEAD")))
	}

	// A display-name edit does not change the readable address or its data.
	_, err = pool.Exec(ctx, `UPDATE repositories SET name = 'Payments Renamed' WHERE id = $1`, repoID)
	require.NoError(t, err)
	renamedClone := clone("owner", httpURL("acme/payments.git"), httpArgs("owner")...)
	assert.Equal(t, commit, strings.TrimSpace(gitRun(t, renamedClone, envFor("owner"), "rev-parse", "HEAD")))

	// Readers may clone but their push is denied without changing refs.
	readerClone := clone("reader", httpURL("acme/payments.git"), httpArgs("reader")...)
	require.NoError(t, os.WriteFile(filepath.Join(readerClone, "reader.proto"), []byte("syntax = \"proto3\";\n"), 0o644))
	gitRun(t, readerClone, envFor("reader"), "config", "user.email", "reader@example.com")
	gitRun(t, readerClone, envFor("reader"), "config", "user.name", "Reader")
	gitRun(t, readerClone, envFor("reader"), "add", ".")
	gitRun(t, readerClone, envFor("reader"), "commit", "-m", "reader change")
	requireGitFails(t, readerClone, envFor("reader"), append(httpArgs("reader"), "push", httpURL("acme/payments.git"), "main:main")...)
	requireGitFails(t, readerClone, envFor("reader"), "push", sshURL(repoID), "main:main")

	// Non-members cannot fetch through either alias.
	requireGitFails(t, "", envFor("outsider"), append(httpArgs("outsider"), "clone", httpURL("acme/payments.git"), filepath.Join(t.TempDir(), "outsider"))...)
	requireGitFails(t, "", envFor("outsider"), "clone", sshURL("acme/payments.git"), filepath.Join(t.TempDir(), "outsider-ssh"))

	require.Equal(t, commit, strings.TrimSpace(gitRun(t, "", nil, "--git-dir", barePath, "rev-parse", "refs/heads/main")))
	require.NotEmpty(t, triggered)
	for _, job := range triggered {
		assert.Equal(t, repoID, job.RepositoryId)
		assert.Equal(t, commit, job.CommitHash)
	}
}

func newGitKeyPair(t *testing.T) (privatePath, publicKey string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	block, err := gossh.MarshalPrivateKey(priv, "")
	require.NoError(t, err)
	privatePath = filepath.Join(t.TempDir(), "id_ed25519")
	require.NoError(t, os.WriteFile(privatePath, pem.EncodeToMemory(block), 0o600))
	sshPub, err := gossh.NewPublicKey(pub)
	require.NoError(t, err)
	return privatePath, strings.TrimSpace(string(gossh.MarshalAuthorizedKey(sshPub)))
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func gitRun(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, err := gitTry(dir, env, args...)
	require.NoError(t, err, "git %v: %s", args, out)
	return out
}

func gitTry(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func requireGitFails(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	out, err := gitTry(dir, env, args...)
	require.Error(t, err, "git %v unexpectedly succeeded: %s", args, out)
}
