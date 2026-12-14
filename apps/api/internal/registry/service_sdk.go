package registry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

func (s *service) UpdateSdkPreferences(
	ctx context.Context,
	req *registryv1.UpdateSdkPreferencesRequest,
) error {
	repositoryId := req.GetId()

	repo, err := s.repository.GetRepositoryById(ctx, repositoryId)
	if err != nil {
		return err
	}

	userId, err := authentication.MustGetUserID(ctx)
	if err != nil {
		return err
	}

	if err := authorization.IsUserOwner(ctx, s.orgRepo, repo.OrganizationId, userId); err != nil {
		return err
	}

	preferences := make([]SdkPreferencesDTO, 0, len(req.GetSdkPreferences()))
	for _, pref := range req.GetSdkPreferences() {
		preferences = append(preferences, SdkPreferencesDTO{
			Id:           uuid.NewString(),
			RepositoryId: repositoryId,
			Sdk:          SdkProtoToDbEnum[pref.GetSdk()],
			Status:       pref.GetStatus(),
		})
	}

	if err := s.repository.UpdateSdkPreferences(ctx, repositoryId, preferences); err != nil {
		return err
	}

	zap.L().Info("sdk preferences updated",
		zap.String("repositoryId", repositoryId),
		zap.Int("count", len(preferences)),
	)

	hasEnabledPreference := false
	for _, pref := range preferences {
		if pref.Status {
			hasEnabledPreference = true
			break
		}
	}

	if !hasEnabledPreference {
		zap.L().Debug("no enabled SDK preferences, skipping SDK trigger job",
			zap.String("repositoryId", repositoryId))
		return nil
	}

	if err := s.enqueueSdkTriggerJob(ctx, repositoryId, repo.Path); err != nil {
		zap.L().Warn("failed to enqueue SDK trigger job",
			zap.String("repositoryId", repositoryId),
			zap.Error(err),
		)
	}

	return nil
}

func (s *service) enqueueSdkTriggerJob(ctx context.Context, repositoryId, repoPath string) error {
	if s.sdkQueue == nil {
		zap.L().Debug("SDK generation queue is not configured, skipping SDK trigger job")
		return nil
	}

	job := &SdkTriggerJobDTO{
		Id:           uuid.NewString(),
		RepositoryId: repositoryId,
		RepoPath:     repoPath,
		Status:       SdkGenerationJobStatusPending,
		Attempts:     0,
		MaxAttempts:  5,
		CreatedAt:    time.Now().UTC(),
	}

	if err := s.sdkQueue.EnqueueSdkTriggerJob(ctx, job); err != nil {
		return err
	}

	zap.L().Info("SDK trigger job enqueued",
		zap.String("repositoryId", repositoryId),
		zap.String("jobId", job.Id),
	)

	return nil
}

var ErrEmptyRepository = errors.New("repository has no commits")

func hasConfiguredSdkPreferences(prefs []SdkPreferencesDTO) bool {
	return len(prefs) > 0
}

func enabledSdksFromPreferences(prefs []SdkPreferencesDTO) []SDK {
	var sdks []SDK
	for _, pref := range prefs {
		if pref.Status {
			sdks = append(sdks, pref.Sdk)
		}
	}
	return sdks
}

func (s *service) resolveRepoPath(repositoryId, repoPath string) string {
	if repoPath != "" {
		return repoPath
	}
	return filepath.Join(s.rootPath, repositoryId)
}

// resolveSdksForCommit treats explicit SDK preferences as the primary source of truth.
// It only falls back to buf.gen.yaml auto-detection for Buf-managed repositories
// that have never had SDK preferences configured.
func (s *service) resolveSdksForCommit(
	ctx context.Context,
	repo *RepositoryDTO,
	sdkPreferences []SdkPreferencesDTO,
	repoFullPath string,
	commitHash string,
) []SDK {
	if hasConfiguredSdkPreferences(sdkPreferences) {
		return enabledSdksFromPreferences(sdkPreferences)
	}

	if repo == nil || !repo.ManagedByBuf {
		return nil
	}

	detectedSdks := s.detectSdksFromRepoCommit(ctx, repoFullPath, commitHash)
	if len(detectedSdks) > 0 {
		zap.L().Info("auto-detected SDKs from buf.gen.yaml",
			zap.String("repositoryId", repo.Id),
			zap.String("commitHash", commitHash),
			zap.Int("sdkCount", len(detectedSdks)))
	}

	return detectedSdks
}

func (s *service) ProcessSdkTrigger(ctx context.Context, repositoryId, repoPath string) error {
	if s.sdkQueue == nil {
		zap.L().Debug("SDK generation queue is not configured, skipping SDK trigger processing")
		return nil
	}

	sdkPreferences, err := s.repository.GetSdkPreferences(ctx, repositoryId)
	if err != nil {
		return err
	}

	var repo *RepositoryDTO
	if hasConfiguredSdkPreferences(sdkPreferences) {
		if len(enabledSdksFromPreferences(sdkPreferences)) == 0 {
			zap.L().Debug("no SDK preferences enabled for repository, skipping SDK generation",
				zap.String("repositoryId", repositoryId))
			return nil
		}
	} else {
		repo, err = s.repository.GetRepositoryById(ctx, repositoryId)
		if err != nil {
			return fmt.Errorf("failed to fetch repository: %w", err)
		}
		if !repo.ManagedByBuf {
			zap.L().Debug("no SDK preferences configured for repository, skipping SDK generation",
				zap.String("repositoryId", repositoryId))
			return nil
		}
	}

	commits, _, err := s.repository.GetCommits(ctx, repoPath, 1, 10000)
	if err != nil {
		if errors.Is(err, ErrEmptyRepository) {
			zap.L().Debug("no commits found in repository, skipping SDK generation",
				zap.String("repositoryId", repositoryId),
				zap.Error(err),
			)
			return nil
		}
		return err
	}

	if len(commits) == 0 {
		zap.L().Debug("no commits in repository, skipping SDK generation",
			zap.String("repositoryId", repositoryId),
		)
		return nil
	}

	repoFullPath := s.resolveRepoPath(repositoryId, repoPath)
	var jobs []*SdkGenerationJobDTO
	now := time.Now().UTC()

	for _, commit := range commits {
		sdks := s.resolveSdksForCommit(ctx, repo, sdkPreferences, repoFullPath, commit.GetId())
		for _, sdk := range sdks {
			jobs = append(jobs, newPendingSdkGenerationJob(repositoryId, commit.GetId(), sdk, now))
		}
	}

	if len(jobs) == 0 {
		zap.L().Debug("no SDKs resolved for repository commits, skipping SDK generation",
			zap.String("repositoryId", repositoryId),
			zap.Int("commitCount", len(commits)),
		)
		return nil
	}

	if err := s.sdkQueue.EnqueueSdkGenerationJobs(ctx, jobs); err != nil {
		return err
	}

	zap.L().Info("SDK generation jobs created from trigger",
		zap.String("repositoryId", repositoryId),
		zap.Int("commitCount", len(commits)),
		zap.Int("jobCount", len(jobs)),
	)

	return nil
}

func newPendingSdkGenerationJob(repositoryId, commitHash string, sdk SDK, now time.Time) *SdkGenerationJobDTO {
	return &SdkGenerationJobDTO{
		Id:           uuid.NewString(),
		RepositoryId: repositoryId,
		CommitHash:   commitHash,
		Sdk:          sdk,
		Status:       SdkGenerationJobStatusPending,
		Attempts:     0,
		MaxAttempts:  5,
		CreatedAt:    now,
	}
}

func (s *service) TriggerSdkGeneration(ctx context.Context, repositoryId, commitHash string) error {
	if s.sdkQueue == nil {
		zap.L().Debug("SDK generation queue is not configured, skipping SDK generation")
		return nil
	}

	repo, err := s.repository.GetRepositoryById(ctx, repositoryId)
	if err != nil {
		return fmt.Errorf("failed to fetch repository: %w", err)
	}

	sdkPreferences, err := s.repository.GetSdkPreferences(ctx, repositoryId)
	if err != nil {
		return err
	}

	repoFullPath := s.resolveRepoPath(repositoryId, repo.Path)
	sdks := s.resolveSdksForCommit(ctx, repo, sdkPreferences, repoFullPath, commitHash)

	if len(sdks) == 0 {
		zap.L().Info("no SDK preferences enabled for repository, skipping SDK generation",
			zap.String("repositoryId", repositoryId),
			zap.String("commitHash", commitHash),
			zap.Bool("preferencesConfigured", hasConfiguredSdkPreferences(sdkPreferences)),
			zap.Bool("managedByBuf", repo.ManagedByBuf))
		s.triggerAsyncDocumentation(repo, commitHash)
		return nil
	}

	now := time.Now().UTC()
	jobs := make([]*SdkGenerationJobDTO, 0, len(sdks))
	for _, sdk := range sdks {
		jobs = append(jobs, newPendingSdkGenerationJob(repositoryId, commitHash, sdk, now))
	}

	if err := s.sdkQueue.EnqueueSdkGenerationJobs(ctx, jobs); err != nil {
		return err
	}

	zap.L().Info("SDK generation jobs triggered",
		zap.String("repositoryId", repositoryId),
		zap.String("commitHash", commitHash),
		zap.Int("jobCount", len(jobs)))

	return nil
}

func (s *service) triggerAsyncDocumentation(repo *RepositoryDTO, commitHash string) {
	repositoryId := repo.Id
	// Trigger documentation generation asynchronously to not block the git client
	// #nosec G118 -- background goroutine needs to outlive the request context
	go func() {
		bgCtx := context.Background()
		repoFullPath := filepath.Join(s.rootPath, repositoryId)
		workDir, err := s.checkoutCommitToTempDir(bgCtx, repoFullPath, commitHash)
		if err != nil {
			zap.L().Error("failed to checkout commit for repo documentation generation",
				zap.String("repositoryId", repositoryId),
				zap.String("commitHash", commitHash),
				zap.Error(err))
			return
		}
		defer func() {
			// #nosec G703 -- workDir is created by os.MkdirTemp
			if removeErr := os.RemoveAll(workDir); removeErr != nil {
				zap.L().Warn("failed to cleanup temp directory", zap.String("path", workDir), zap.Error(removeErr))
			}
		}()

		if err := s.GenerateDocumentation(bgCtx, repo, commitHash, workDir); err != nil {
			zap.L().Error("failed to generate documentation for repo",
				zap.String("repositoryId", repositoryId),
				zap.String("commitHash", commitHash),
				zap.Error(err))
		}
	}()
}

func (s *service) detectSdksFromRepoCommit(ctx context.Context, repoPath, commitHash string) []SDK {
	if commitHash == "" {
		commitHash = "HEAD"
	}

	runner := s.commandRunner()
	output, err := runner.Run(ctx, "git", []string{"ls-tree", "-r", "--name-only", commitHash}, repoPath)
	if err != nil {
		return nil
	}

	var bufGenPaths []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if filepath.Base(line) == "buf.gen.yaml" && !sdkgenerator.IsSkippedPath(line) {
			bufGenPaths = append(bufGenPaths, line)
		}
	}

	if len(bufGenPaths) == 0 {
		return nil
	}

	var allSdks []SDK
	seen := make(map[SDK]bool)

	for _, p := range bufGenPaths {
		content, showErr := runner.Run(ctx, "git", []string{"show", fmt.Sprintf("%s:%s", commitHash, p)}, repoPath)
		if showErr != nil {
			continue
		}

		for _, sdk := range detectSdksFromBufGen(content) {
			if !seen[sdk] {
				seen[sdk] = true
				allSdks = append(allSdks, sdk)
			}
		}
	}

	return allSdks
}

type bufGenSdkRule struct {
	sdk      SDK
	patterns []string
}

var bufGenSdkRules = []bufGenSdkRule{
	{sdk: SdkGoConnectRpc, patterns: []string{"connect-go", "connectrpc/go"}},
	{sdk: SdkGoProtobuf, patterns: []string{"protoc-gen-go", "protocolbuffers/go"}},
	{sdk: SdkGoGrpc, patterns: []string{"grpc-go", "go-grpc", "grpc/go"}},
	{sdk: SdkJsConnectrpc, patterns: []string{"connect-query", "connectrpc/es"}},
	{sdk: SdkJsBufbuildEs, patterns: []string{"bufbuild/es", "protoc-gen-es"}},
	{sdk: SdkJsProtobuf, patterns: []string{"protobuf/js", "protocolbuffers/js"}},
	{sdk: SdkRustProtobuf, patterns: []string{"prost"}},
	{sdk: SdkRustGrpc, patterns: []string{"tonic"}},
	{sdk: SdkJavaProtobuf, patterns: []string{"protocolbuffers/java"}},
	{sdk: SdkJavaGrpc, patterns: []string{"grpc/java"}},
	{sdk: SdkCsharpProtobuf, patterns: []string{"protocolbuffers/csharp"}},
	{sdk: SdkCsharpGrpc, patterns: []string{"grpc/csharp"}},
}

func detectSdksFromBufGen(content []byte) []SDK {
	text := string(content)
	var sdks []SDK

	for _, rule := range bufGenSdkRules {
		for _, pattern := range rule.patterns {
			if strings.Contains(text, pattern) {
				sdks = append(sdks, rule.sdk)
				break
			}
		}
	}

	return sdks
}

func (s *service) GenerateSDK(ctx context.Context, repositoryId, commitHash string, sdk SDK) error {
	repoFullPath := filepath.Join(s.rootPath, repositoryId)

	repo, err := s.repository.GetRepositoryById(ctx, repositoryId)
	if err != nil {
		return fmt.Errorf("failed to fetch repository: %w", err)
	}

	workDir, err := s.checkoutCommitToTempDir(ctx, repoFullPath, commitHash)
	if err != nil {
		return fmt.Errorf("failed to checkout commit: %w", err)
	}
	defer func() {
		if removeErr := os.RemoveAll(workDir); removeErr != nil {
			zap.L().Warn("failed to cleanup temp directory", zap.String("path", workDir), zap.Error(removeErr))
		}
	}()

	registry := s.sdkRegistry
	if repo.ManagedByBuf {
		registry = s.bufRegistry
	}

	generator, err := registry.Get(sdkgenerator.SDK(sdk))
	if err != nil {
		return fmt.Errorf("unsupported SDK type: %s", sdk)
	}

	sdkDirName := generator.DirName()
	outputPath := filepath.Join(s.sdkPath, repo.OrganizationId, repositoryId, commitHash, sdkDirName)

	var goPackagePrefix string
	if generator.SDK().IsGo() {
		moduleBasePath := "localhost"
		if s.cfg != nil {
			moduleBasePath = s.cfg.SdkGeneration.GetModuleBasePath()
		}
		goPackagePrefix = fmt.Sprintf("%s/sdk/%s/%s/%s/%s", moduleBasePath, repo.OrganizationId, repositoryId, commitHash, sdkDirName)
	}

	output, err := sdkgenerator.GenerateFromRepo(ctx, generator, sdkgenerator.GeneratorInput{
		RepoPath: workDir, OutputPath: outputPath, GoPackagePrefix: goPackagePrefix,
		Cache: s.bufCache, ManagedByBuf: repo.ManagedByBuf, OrganizationId: repo.OrganizationId, RepositoryId: repositoryId,
	})
	if err != nil {
		zap.L().Error("SDK generation failed",
			zap.String("sdk", string(sdk)),
			zap.Error(err))
		return fmt.Errorf("SDK generation failed: %w", err)
	}

	zap.L().Info("SDK generated successfully",
		zap.String("repositoryId", repositoryId),
		zap.String("commitHash", commitHash),
		zap.String("sdk", string(sdk)),
		zap.Bool("managedByBuf", repo.ManagedByBuf),
		zap.String("outputPath", output.OutputPath))

	if err := s.installSdkDependencies(ctx, output.OutputPath, sdk, repo.OrganizationId, repositoryId, commitHash); err != nil {
		zap.L().Warn("failed to install SDK dependencies, but SDK generation succeeded",
			zap.Error(err))
	}

	if err := s.commitSdkToRepo(ctx, repo.OrganizationId, repositoryId, commitHash, sdk); err != nil {
		zap.L().Warn("failed to commit SDK to git repo, but SDK generation succeeded",
			zap.Error(err))
	}

	if err := s.GenerateDocumentation(ctx, repo, commitHash, workDir); err != nil {
		zap.L().Warn("documentation generation failed, but SDK generation succeeded",
			zap.Error(err))
	}

	return nil
}

func (s *service) GenerateDocumentation(ctx context.Context, repo *RepositoryDTO, commitHash, repoPath string) error {
	repositoryId := repo.Id
	outputPath := filepath.Join(s.sdkPath, repo.OrganizationId, repositoryId, commitHash, "docs")
	indexPath := filepath.Join(outputPath, "index.md")
	if info, err := os.Stat(indexPath); err == nil && info.Size() > 0 {
		zap.L().Debug("documentation already generated for commit, skipping",
			zap.String("repositoryId", repositoryId),
			zap.String("commitHash", commitHash),
			zap.String("outputPath", outputPath))
		return nil
	}

	if _, err := sdkgenerator.GenerateFromRepo(ctx, s.docGenerator, sdkgenerator.GeneratorInput{
		RepoPath: repoPath, OutputPath: outputPath, Cache: s.bufCache,
		ManagedByBuf: repo.ManagedByBuf, OrganizationId: repo.OrganizationId, RepositoryId: repositoryId,
	}); err != nil {
		zap.L().Error("documentation generation failed",
			zap.String("repositoryId", repositoryId),
			zap.String("commitHash", commitHash),
			zap.Error(err))
		return fmt.Errorf("documentation generation failed: %w", err)
	}

	zap.L().Info("documentation generated successfully",
		zap.String("repositoryId", repositoryId),
		zap.String("commitHash", commitHash),
		zap.String("outputPath", outputPath))

	return nil
}
