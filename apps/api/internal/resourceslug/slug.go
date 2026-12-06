package resourceslug

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
)

const maxBaseLength = 42

var nonSlugCharacters = regexp.MustCompile(`[^A-Za-z0-9]+`)
var slugShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*(--([2-9]|[1-9][0-9]+))?$`)

func Base(name, fallback, uuidPrefix string) string {
	base := strings.ToLower(strings.Trim(nonSlugCharacters.ReplaceAllString(name, "-"), "-"))
	base = strings.TrimRight(base[:min(len(base), maxBaseLength)], "-")
	if base == "" {
		return fallback
	}
	if IsUUID(base) {
		return uuidPrefix + base
	}
	return base
}

func IsUUID(value string) bool {
	return len(value) == 36 && uuid.Validate(value) == nil
}

func Valid(value string) bool {
	base, _, _ := strings.Cut(value, "--")
	return len(base) <= maxBaseLength && slugShape.MatchString(value)
}
