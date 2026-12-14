package registry

import (
	"errors"
	"fmt"
	"net/http"

	"connectrpc.com/connect"
	"go.uber.org/zap"

	"hasir/api/internal/user"
	"hasir/api/pkg/sdkgenerator"
)

type GitHttpHandler struct {
	service      Service
	userRepo     user.Repository
	repositories Repository
	reposPath    string
	runner       sdkgenerator.StreamRunner
}

func NewGitHttpHandler(service Service, userRepo user.Repository, repositories Repository, reposPath string) *GitHttpHandler {
	return &GitHttpHandler{
		service:      service,
		userRepo:     userRepo,
		repositories: repositories,
		reposPath:    reposPath,
		runner:       sdkgenerator.NewDefaultCommandRunner(),
	}
}

func (h *GitHttpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userId, err := h.authenticate(r)
	if err != nil {
		h.requireAuth(w)
		return
	}

	address, endpoint, err := parseGitHTTPPath(r.URL.EscapedPath())
	if err != nil || (endpoint != gitInfoRefs && r.Method != http.MethodPost) {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	gitCommand := endpoint
	if endpoint == gitInfoRefs {
		switch r.URL.Query().Get("service") {
		case gitUploadPack:
			gitCommand = gitUploadPack
		case gitReceivePack:
			gitCommand = gitReceivePack
		default:
			http.Error(w, "Invalid service", http.StatusBadRequest)
			return
		}
	}

	repoPath, err := resolveGitPath(r.Context(), h.reposPath, address, h.repositories)
	if err != nil {
		switch {
		case errors.Is(err, errInvalidGitAddress):
			http.Error(w, "Invalid repository", http.StatusBadRequest)
		case connect.CodeOf(err) == connect.CodeNotFound:
			http.Error(w, "Permission denied", http.StatusForbidden)
		default:
			zap.L().Error("Git address resolution failed", zap.Error(err))
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}
	operation := SshOperationRead
	if gitCommand == gitReceivePack {
		operation = SshOperationWrite
	}

	hasAccess, err := h.service.ValidateSshAccess(r.Context(), userId, repoPath, operation)
	if err != nil {
		zap.L().Error("Access validation failed", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if !hasAccess {
		http.Error(w, "Permission denied", http.StatusForbidden)
		return
	}

	switch endpoint {
	case gitInfoRefs:
		h.handleInfoRefs(w, r, repoPath, gitCommand)
	case gitUploadPack:
		h.handleUploadPack(w, r, repoPath)
	case gitReceivePack:
		h.handleReceivePack(w, r, repoPath)
	}
}

func (h *GitHttpHandler) requireAuth(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="Git Repository"`)
	http.Error(w, "Authentication required", http.StatusUnauthorized)
}

func (h *GitHttpHandler) authenticate(r *http.Request) (string, error) {
	_, apiKey, ok := r.BasicAuth()
	if !ok || apiKey == "" {
		return "", fmt.Errorf("missing credentials")
	}

	userDTO, err := h.userRepo.GetUserByApiKey(r.Context(), apiKey)
	if err != nil {
		return "", err
	}

	return userDTO.Id, nil
}

func writeGitSmartHttpAdvertisement(w http.ResponseWriter, serviceName string) {
	w.Header().Set("Content-Type", fmt.Sprintf("application/x-%s-advertisement", serviceName))
	w.Header().Set("Cache-Control", "no-cache")

	pktLine := fmt.Sprintf("# service=%s\n", serviceName)
	// #nosec G705 -- serviceName validated against whitelist, content-type is not HTML
	_, _ = fmt.Fprintf(w, "%04x%s", len(pktLine)+4, pktLine)
	_, _ = fmt.Fprint(w, "0000")
}

func (h *GitHttpHandler) handleInfoRefs(w http.ResponseWriter, r *http.Request, repoPath, gitCommand string) {
	writeGitSmartHttpAdvertisement(w, gitCommand)
	if err := h.runner.Stream(r.Context(), gitCommand, []string{"--stateless-rpc", "--advertise-refs", repoPath}, "", nil, w, w); err != nil {
		zap.L().Error("Failed to run git command", zap.String("service", gitCommand), zap.Error(err))
	}
}

func (h *GitHttpHandler) handleUploadPack(w http.ResponseWriter, r *http.Request, repoPath string) {
	w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	w.Header().Set("Cache-Control", "no-cache")

	if err := h.runner.Stream(r.Context(), gitUploadPack, []string{"--stateless-rpc", repoPath}, "", r.Body, w, w); err != nil {
		zap.L().Error("git-upload-pack failed", zap.Error(err))
	}
}

func (h *GitHttpHandler) handleReceivePack(w http.ResponseWriter, r *http.Request, repoPath string) {
	w.Header().Set("Content-Type", "application/x-git-receive-pack-result")
	w.Header().Set("Cache-Control", "no-cache")

	message := fmt.Sprintf("\x02%s", banner)
	pktLine := fmt.Sprintf("%04x%s", len(message)+4, message)
	_, _ = w.Write([]byte(pktLine))

	unlock := lockRepoRefUpdate(repoPath)
	err := h.runner.Stream(r.Context(), gitReceivePack, []string{"--stateless-rpc", repoPath}, "", r.Body, w, w)
	unlock()
	if err != nil {
		zap.L().Error("git-receive-pack failed", zap.Error(err))
		return
	}

	triggerSdkGenerationAfterPush(r.Context(), h.service, repoPath)
}
