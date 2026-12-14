package registry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"connectrpc.com/connect"
	"github.com/gliderlabs/ssh"
	"github.com/google/shlex"
	"go.uber.org/zap"

	"hasir/api/pkg/sdkgenerator"
)

const banner = `
██╗  ██╗ █████╗ ███████╗██╗██████╗
██║  ██║██╔══██╗██╔════╝██║██╔══██╗
███████║███████║███████╗██║██████╔╝
██╔══██║██╔══██║╚════██║██║██╔══██╗
██║  ██║██║  ██║███████║██║██║  ██║
╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝╚═╝╚═╝  ╚═╝

Protocol Buffer Schema Registry
`

type GitSshHandler struct {
	service      Service
	repositories Repository
	reposPath    string
	runner       sdkgenerator.StreamRunner
}

func NewGitSshHandler(service Service, repositories Repository, reposPath string) *GitSshHandler {
	return &GitSshHandler{
		service:      service,
		repositories: repositories,
		reposPath:    reposPath,
		runner:       sdkgenerator.NewDefaultCommandRunner(),
	}
}

func (h *GitSshHandler) HandleSession(session ssh.Session, userId string) error {
	cmd := session.RawCommand()
	if cmd == "" {
		_, _ = fmt.Fprint(session, banner)
		_, _ = fmt.Fprintf(session, "\n✅ SSH connection successful!\n")
		_, _ = fmt.Fprintf(session, "🔐 Authentication completed.\n\n")
		return nil
	}

	if strings.ContainsAny(cmd, "#\r\n") {
		return errors.New("invalid Git command format")
	}
	parts, err := shlex.Split(cmd)
	if err != nil || len(parts) != 2 {
		return errors.New("invalid Git command format")
	}
	address := strings.TrimPrefix(parts[1], "/")
	var gitCmd string
	var operation SshOperation
	switch parts[0] {
	case gitUploadPack:
		gitCmd, operation = gitUploadPack, SshOperationRead
	case gitReceivePack:
		gitCmd, operation = gitReceivePack, SshOperationWrite
	default:
		return errors.New("unsupported Git command")
	}

	ctx := session.Context()
	fullRepoPath, err := resolveGitPath(ctx, h.reposPath, address, h.repositories)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return errors.New("permission denied")
		}
		return fmt.Errorf("failed to resolve repository: %w", err)
	}
	hasAccess, err := h.service.ValidateSshAccess(ctx, userId, fullRepoPath, operation)
	if err != nil {
		zap.L().Error("Access validation failed", zap.String("userId", userId), zap.Error(err))
		return fmt.Errorf("access validation failed: %w", err)
	}

	if !hasAccess {
		zap.L().Warn("SSH access denied", zap.String("userId", userId), zap.String("operation", string(operation)))
		return fmt.Errorf("permission denied")
	}

	absRepoPath, err := filepath.Abs(fullRepoPath)
	if err != nil {
		zap.L().Error("Failed to get absolute path", zap.String("path", fullRepoPath), zap.Error(err))
		return fmt.Errorf("failed to resolve repository path: %w", err)
	}

	zap.L().Info("Executing Git command",
		zap.String("userId", userId),
		zap.String("command", gitCmd),
		zap.String("repoPath", absRepoPath))

	if _, err := os.Stat(absRepoPath); os.IsNotExist(err) {
		zap.L().Error("Repository path does not exist", zap.String("path", absRepoPath))
		return fmt.Errorf("repository not found: %s", absRepoPath)
	}

	if _, err := os.Stat(filepath.Join(absRepoPath, "HEAD")); os.IsNotExist(err) {
		zap.L().Error("Not a valid git repository", zap.String("path", absRepoPath))
		return fmt.Errorf("not a git repository: %s", absRepoPath)
	}

	zap.L().Debug("Starting git command",
		zap.String("command", gitCmd),
		zap.String("repoPath", absRepoPath))

	var unlock func()
	if operation == SshOperationWrite {
		unlock = lockRepoRefUpdate(absRepoPath)
	}

	err = h.runner.Stream(ctx, gitCmd, []string{absRepoPath}, filepath.Dir(absRepoPath), session, session, session.Stderr())
	if unlock != nil {
		unlock()
	}
	if err != nil {
		zap.L().Error("Git command failed", zap.Error(err))
		return err
	}

	if operation == SshOperationWrite {
		h.triggerSdkGenerationAfterPush(absRepoPath)
	}

	return nil
}

func (h *GitSshHandler) triggerSdkGenerationAfterPush(repoPath string) {
	triggerSdkGenerationAfterPush(context.Background(), h.service, repoPath)
}

func triggerSdkGenerationAfterPush(ctx context.Context, svc Service, repoPath string) {
	repoId := filepath.Base(repoPath)

	commitHash, err := getLatestCommitHash(repoPath)
	if err != nil {
		zap.L().Warn("failed to get latest commit hash for SDK generation",
			zap.String("repoId", repoId),
			zap.Error(err))
		return
	}

	hasProtoFiles, err := svc.HasProtoFiles(ctx, repoPath, commitHash)
	if err != nil {
		zap.L().Warn("failed to check for proto files",
			zap.String("repoId", repoId),
			zap.Error(err))
		return
	}

	if !hasProtoFiles {
		zap.L().Info("skipping SDK generation: repository contains no proto files",
			zap.String("repoId", repoId),
			zap.String("commitHash", commitHash))
		return
	}

	if err := svc.TriggerSdkGeneration(ctx, repoId, commitHash); err != nil {
		zap.L().Error("failed to trigger SDK generation",
			zap.String("repoId", repoId),
			zap.String("commitHash", commitHash),
			zap.Error(err))
	}
}

var (
	repoRefLocksMu sync.Mutex
	repoRefLocks   = make(map[string]*sync.Mutex)
)

func lockRepoRefUpdate(repoPath string) func() {
	key := filepath.Clean(repoPath)
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}

	repoRefLocksMu.Lock()
	mu, ok := repoRefLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		repoRefLocks[key] = mu
	}
	repoRefLocksMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

func resolveHeadCommit(repoPath string) (string, error) {
	output, err := sdkgenerator.NewDefaultCommandRunner().Run(context.Background(),
		"git", []string{"rev-parse", "--verify", "HEAD"}, repoPath)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(output)), nil
}

func getLatestCommitHash(repoPath string) (string, error) {
	if hash, err := resolveHeadCommit(repoPath); err == nil {
		return hash, nil
	}

	// Coordinate fallback HEAD repair with ref updates so HEAD is only rewritten
	// while its current target remains unborn.
	unlock := lockRepoRefUpdate(repoPath)
	defer unlock()

	if hash, err := resolveHeadCommit(repoPath); err == nil {
		return hash, nil
	}

	// HEAD may point to an unborn branch (e.g. repo created with master, pushed to main).
	// Resolve and point HEAD to an existing branch (preferring main, then master, then first available).
	ctx := context.Background()
	runner := sdkgenerator.NewDefaultCommandRunner()
	branchOut, branchErr := runner.Run(ctx, "git", []string{"for-each-ref", "--format=%(refname)", "refs/heads/"}, repoPath)
	if branchErr != nil {
		return "", fmt.Errorf("failed to list branches: %w", branchErr)
	}

	branches := strings.Fields(string(branchOut))
	if len(branches) == 0 {
		return "", errors.New("repository has no commits")
	}

	target := branches[0]
	for _, b := range branches {
		if b == "refs/heads/main" {
			target = b
			break
		}
		if b == "refs/heads/master" && target != "refs/heads/main" {
			target = b
		}
	}

	if hash, err := resolveHeadCommit(repoPath); err == nil {
		return hash, nil
	}

	if _, symErr := runner.Run(ctx, "git", []string{"symbolic-ref", "HEAD", target}, repoPath); symErr != nil {
		return "", fmt.Errorf("failed to update HEAD to %s: %w", target, symErr)
	}

	hash, err := resolveHeadCommit(repoPath)
	if err != nil {
		return "", fmt.Errorf("failed to get commit hash after updating HEAD: %w", err)
	}

	return hash, nil
}
