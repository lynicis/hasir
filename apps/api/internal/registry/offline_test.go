package registry_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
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

	"github.com/gliderlabs/ssh"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	gossh "golang.org/x/crypto/ssh"

	"hasir/api/internal/registry"
	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	"hasir/api/pkg/config"
	pgorg "hasir/api/pkg/postgres/organization"
	pgregistry "hasir/api/pkg/postgres/registry"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

func offlineTestDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	db, err := postgres.Run(ctx, "postgres:16-alpine", postgres.BasicWaitStrategies(), postgres.WithSQLDriver("pgx"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Terminate(context.Background())) })
	dsn, err := db.ConnectionString(ctx)
	require.NoError(t, err)
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	files, err := filepath.Glob("../../migrations/*.up.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		sql, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(sql))
		require.NoError(t, err, file)
	}
	return pool
}

func localPluginManifest(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	hash := func(name, module string) string {
		t.Helper()
		path, err := exec.LookPath(name)
		if err != nil {
			ctx := sdkgenerator.WithEnv(t.Context(), "GOBIN="+bin, "GOWORK=off")
			_, err = sdkgenerator.NewDefaultCommandRunner().Run(ctx, "go", []string{"install", module}, bin)
			require.NoError(t, err)
			path = filepath.Join(bin, name)
		}
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		return fmt.Sprintf("%x", sha256.Sum256(data))
	}
	manifest := fmt.Sprintf(`{"protoc-gen-go":{"sha256":"%s"},"protoc-gen-doc":{"sha256":"%s"}}`,
		hash("protoc-gen-go", "google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12"),
		hash("protoc-gen-doc", "github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc@v1.5.1"))
	path := filepath.Join(bin, "plugin-checksums.json")
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0o600))
	return path
}

func pushOfflineSchema(t *testing.T, handler *registry.GitSshHandler, owner, id string) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	block, err := gossh.MarshalPrivateKey(priv, "")
	require.NoError(t, err)
	key := filepath.Join(t.TempDir(), "id_ed25519")
	require.NoError(t, os.WriteFile(key, pem.EncodeToMemory(block), 0o600))
	public, err := gossh.NewPublicKey(pub)
	require.NoError(t, err)
	server := &ssh.Server{
		PublicKeyHandler: func(_ ssh.Context, k ssh.PublicKey) bool { return ssh.KeysEqual(public, k) },
		Handler: func(session ssh.Session) {
			if err := handler.HandleSession(session, owner); err != nil {
				_, _ = fmt.Fprintln(session.Stderr(), err)
				_ = session.Exit(1)
			}
		},
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ctx = sdkgenerator.WithEnv(ctx, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_SSH_COMMAND=ssh -F /dev/null -i '"+key+"' -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null")
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := sdkgenerator.NewDefaultCommandRunner().Run(ctx, "git", args, dir)
		require.NoError(t, err)
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "buf.yaml"), []byte("version: v2\ndeps:\n  - buf.build/bufbuild/protovalidate\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "order.proto"), []byte(`syntax = "proto3";
package orders.v1;
import "buf/validate/validate.proto";
message Order { string id = 1 [(buf.validate.field).string.min_len = 1]; }
`), 0o600))
	git("add", "buf.yaml", "order.proto")
	git("-c", "user.email=owner@example.com", "-c", "user.name=Owner", "commit", "-m", "Order schema without a lock")
	git("push", "ssh://git@"+listener.Addr().String()+"/"+id+".git", "main:main")
	return git("rev-parse", "HEAD")
}

func TestOfflineSdkGeneration(t *testing.T) {
	pool := offlineTestDatabase(t)
	t.Chdir(t.TempDir())
	org, owner := uuid.NewString(), uuid.NewString()
	ctx := context.WithValue(t.Context(), authentication.UserIDKey, owner)
	_, err := pool.Exec(ctx, `INSERT INTO users (id, username, email, password) VALUES ($1, 'owner', 'owner@example.com', '')`, owner)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO organizations (id, name, slug, created_by) VALUES ($1, 'Acme', 'acme', $2)`, org, owner)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO organization_members (id, organization_id, user_id, role) VALUES ($1, $2, $3, 'owner')`, uuid.NewString(), org, owner)
	require.NoError(t, err)
	repo := pgregistry.NewPgRepositoryWithPool(pool, nil)
	roles := authorization.NewOrgRepositoryAdapter(pgorg.NewOrganizationRepositoryWithPool(pool, nil))
	queue := pgregistry.NewSdkGenerationJobQueue(pool, repo.GetTracer())
	cfg := &config.Config{SdkGeneration: config.SdkGenerationConfig{
		CachePath: t.TempDir(), OutputPath: t.TempDir(), GoModCachePath: t.TempDir(), PluginChecksumsPath: localPluginManifest(t),
	}}
	create := func(svc registry.Service, name string) string {
		t.Helper()
		require.NoError(t, svc.CreateRepository(ctx, &registryv1.CreateRepositoryRequest{Name: name, OrganizationId: org, ManagedByBuf: true}))
		r, err := repo.GetRepositoryByName(ctx, name)
		require.NoError(t, err)
		return r.Id
	}
	online := registry.NewService(repo, roles, queue, cfg)
	first := create(online, "seed")
	pin, err := online.CacheRepositoryPackage(ctx, &registryv1.CacheRepositoryPackageRequest{RepositoryId: first, ModuleName: "buf.build/bufbuild/protovalidate"})
	require.NoError(t, err)
	require.NotEmpty(t, pin.Digest)

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t.Errorf("unexpected offline network request to %s", req.Host)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer proxy.Close()
	ctx = sdkgenerator.WithEnv(ctx, "HTTPS_PROXY="+proxy.URL, "HTTP_PROXY="+proxy.URL, "NO_PROXY=")
	cfg.SdkGeneration.OfflineMode = true
	offline := registry.NewService(repo, roles, queue, cfg)
	id := create(offline, "orders")
	require.NoError(t, repo.UpdateSdkPreferences(ctx, id, []registry.SdkPreferencesDTO{{Id: uuid.NewString(), Sdk: registry.SdkGoProtobuf, Status: true}}))
	commit := pushOfflineSchema(t, registry.NewGitSshHandler(offline, repo, registry.DefaultReposPath), owner, id)
	queue.Start(ctx, offline, offline, 1, 50*time.Millisecond)
	defer queue.Stop()
	var status, message string
	require.Eventually(t, func() bool {
		err := pool.QueryRow(ctx, `SELECT status, coalesce(error_message, '') FROM sdk_generation_jobs
			WHERE repository_id = $1 AND commit_hash = $2`, id, commit).Scan(&status, &message)
		return err == nil && (status == "completed" || status == "failed")
	}, 30*time.Second, 100*time.Millisecond)
	require.Equal(t, "completed", status, message)
	rows, err := repo.ListCachedPackages(ctx, id)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "seeded", rows[0].Source)
	require.Equal(t, pin.Digest, rows[0].Digest)
	out := filepath.Join(cfg.SdkGeneration.OutputPath, org, id, commit)
	generated, err := sdkgenerator.NewDefaultCommandRunner().Run(ctx, "git", []string{"show", "refs/tags/" + commit + ":order.pb.go"}, filepath.Join(out, "go-protobuf"))
	require.NoError(t, err)
	require.Contains(t, string(generated), "type Order struct")
	docs, err := os.ReadFile(filepath.Join(out, "docs", "index.md"))
	require.NoError(t, err)
	require.Contains(t, string(docs), "Order")
}
