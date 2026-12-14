package sdkgenerator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

type DocumentationGenerator struct {
	*protocGenerator
}

func NewDocumentationGenerator(runner CommandRunner) *DocumentationGenerator {
	return &DocumentationGenerator{
		protocGenerator: newProtocGenerator("", "docs", runner, buildDocumentationArgs),
	}
}

func (g *DocumentationGenerator) Generate(ctx context.Context, input GeneratorInput) (*GeneratorOutput, error) {
	ws, err := ResolveBufWorkspace(input.RepoPath)
	if err != nil {
		return nil, err
	}

	var output *GeneratorOutput
	if ws.HasConfig || input.ManagedByBuf {
		docs := NewBufGenerator("", "docs", g.runner, []BufGenPlugin{{
			Remote: "buf.build/community/pseudomuto-doc", LocalBinary: "protoc-gen-doc", Opt: "markdown,index.md",
		}}, nil)
		output, err = docs.generate(ctx, input, ws)
	} else {
		output, err = g.protocGenerator.Generate(ctx, input)
	}

	if err != nil {
		return nil, err
	}

	indexMdPath := filepath.Join(input.OutputPath, "index.md")
	if _, err := os.Stat(indexMdPath); err == nil {
		if err := removeScalarValueTypesSection(indexMdPath); err != nil {
			return output, err
		}
	}

	return output, nil
}

func removeScalarValueTypesSection(filePath string) error {
	// #nosec G304 -- filePath is constructed from validated input.OutputPath which is already
	content, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	var filteredLines []string
	inScalarSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.EqualFold(trimmed, "- [Scalar Value Types](#scalar-value-types)") {
			continue
		}

		if strings.HasPrefix(trimmed, "#") &&
			(strings.Contains(strings.ToLower(trimmed), "scalar value types") ||
				strings.Contains(strings.ToLower(trimmed), "scalar value type")) {
			inScalarSection = true
			continue
		}

		if inScalarSection {
			if strings.HasPrefix(trimmed, "#") {
				inScalarSection = false
				filteredLines = append(filteredLines, line)
				continue
			}
			continue
		}

		filteredLines = append(filteredLines, line)
	}

	filteredContent := strings.Join(filteredLines, "\n")
	originalContent := string(content)
	if strings.HasSuffix(originalContent, "\n") && !strings.HasSuffix(filteredContent, "\n") {
		filteredContent += "\n"
	}

	// #nosec G306 G703 -- documentation files need to be readable by the server process serving them
	return os.WriteFile(filePath, []byte(filteredContent), 0o644)
}

func buildDocumentationArgs(input GeneratorInput) []string {
	args := []string{
		"--proto_path=" + filepath.Clean(input.RepoPath),
		"--doc_out=" + filepath.Clean(input.OutputPath),
		"--doc_opt=markdown,index.md",
	}
	return append(args, input.ProtoFiles...)
}
