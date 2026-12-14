package sdkgenerator

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandRunnerWithEnv(t *testing.T) {
	runner := NewDefaultCommandRunner()
	original := os.Getenv("BUF_CACHE_DIR")
	ctx := WithEnv(t.Context(), "BUF_CACHE_DIR=/default", "GOMODCACHE=/go", "npm_config_cache=/npm")
	for _, org := range []string{"one", "two"} {
		t.Run(org, func(t *testing.T) {
			t.Parallel()
			job := WithEnv(ctx, "BUF_CACHE_DIR=/"+org, "BUF_TOKEN="+org)
			args := []string{"-c", `printf '%s' "$BUF_CACHE_DIR:$BUF_TOKEN:$GOMODCACHE:$npm_config_cache"`}
			want := "/" + org + ":" + org + ":/go:/npm"
			dir := t.TempDir()
			for _, run := range []func(context.Context, string, []string, string) ([]byte, error){runner.Run, runner.RunCombined} {
				out, err := run(job, "sh", args, dir)
				require.NoError(t, err)
				assert.Equal(t, want, string(out))
			}
			var out bytes.Buffer
			require.NoError(t, runner.Stream(job, "sh", args, dir, nil, &out, nil))
			assert.Equal(t, want, out.String())
			require.NoError(t, runner.Pipe(job, "sh", []string{"-c", `echo "$BUF_CACHE_DIR"`}, dir,
				"sh", []string{"-c", `read dir && test "$dir" = "/$BUF_TOKEN"`}, dir))
			assert.Equal(t, original, os.Getenv("BUF_CACHE_DIR"))
		})
	}
	mock := NewMockCommandRunner()
	mock.RunFunc = func(ctx context.Context, name string, args []string, dir string) ([]byte, error) {
		assert.Contains(t, command(ctx, name, args, dir).Environ(), "BUF_CACHE_DIR=/default")
		return nil, nil
	}
	_, err := mock.Run(ctx, "buf", nil, t.TempDir())
	require.NoError(t, err)
}

func TestDefaultCommandRunner(t *testing.T) {
	runner := NewDefaultCommandRunner()
	ctx := context.Background()

	t.Run("Run succeeds and captures stdout", func(t *testing.T) {
		out, err := runner.Run(ctx, "echo", []string{"hello"}, t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, "hello\n", string(out))
	})

	t.Run("Run returns stderr in error on failure", func(t *testing.T) {
		_, err := runner.Run(ctx, "sh", []string{"-c", "echo boom >&2; exit 1"}, t.TempDir())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "boom")
	})

	t.Run("RunCombined returns output even when command exits non-zero", func(t *testing.T) {
		out, err := runner.RunCombined(ctx, "sh", []string{"-c", "echo partial; exit 1"}, t.TempDir())
		require.Error(t, err)
		assert.Contains(t, string(out), "partial")
	})

	t.Run("Stream forwards stdin, stdout and stderr and returns exit failure", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := runner.Stream(ctx, "sh", []string{"-c", "cat; printf warning >&2; exit 1"}, t.TempDir(), strings.NewReader("body"), &stdout, &stderr)
		require.Error(t, err)
		assert.Equal(t, "body", stdout.String())
		assert.Equal(t, "warning", stderr.String())
	})

	t.Run("Pipe streams stdout from source to destination", func(t *testing.T) {
		dir := t.TempDir()
		err := runner.Pipe(ctx, "echo", []string{"piped"}, dir, "cat", nil, dir)
		require.NoError(t, err)
	})

	t.Run("Pipe returns error when source command fails", func(t *testing.T) {
		dir := t.TempDir()
		err := runner.Pipe(ctx, "sh", []string{"-c", "exit 2"}, dir, "cat", nil, dir)
		require.Error(t, err)
	})

	t.Run("Pipe does not deadlock when destination fails to start with large source output", func(t *testing.T) {
		dir := t.TempDir()
		timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		err := runner.Pipe(
			timeoutCtx,
			"dd", []string{"if=/dev/zero", "bs=4096", "count=128"}, dir,
			"nonexistent-hasir-dst-binary", nil, dir,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to start nonexistent-hasir-dst-binary")
		assert.NoError(t, timeoutCtx.Err(), "Pipe should return promptly without hitting context deadline")
	})

	t.Run("Pipe does not deadlock when destination exits early with large source output", func(t *testing.T) {
		dir := t.TempDir()
		timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		err := runner.Pipe(
			timeoutCtx,
			"dd", []string{"if=/dev/zero", "bs=4096", "count=128"}, dir,
			"sh", []string{"-c", "exit 1"}, dir,
		)
		require.Error(t, err)
		assert.NoError(t, timeoutCtx.Err(), "Pipe should return promptly without hitting context deadline")
	})
}
