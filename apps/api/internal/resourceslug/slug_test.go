package resourceslug

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBase(t *testing.T) {
	data, err := os.ReadFile("../../testdata/resource-slugs.json")
	require.NoError(t, err)
	var fixtures []struct{ Name, Organization, Repository string }
	require.NoError(t, json.Unmarshal(data, &fixtures))
	require.NotEmpty(t, fixtures)
	for _, fixture := range fixtures {
		t.Run(fixture.Name, func(t *testing.T) {
			assert.Equal(t, fixture.Organization, Base(fixture.Name, "organization", "org-"))
			assert.Equal(t, fixture.Repository, Base(fixture.Name, "repository", "repo-"))
		})
	}
}

func TestValid(t *testing.T) {
	for _, value := range []string{"payments", "payments-billing", "org-abcdef01-2345-6789-abcd-ef0123456789", "payments--2", "payments--10"} {
		assert.True(t, Valid(value), value)
	}
	for _, value := range []string{"", "Payments", "payments--1", "payments--02", "-payments", "payments-", "payments--", "payments_2", "payments--2-extra", strings.Repeat("a", 43), "payments--2--3"} {
		assert.False(t, Valid(value), value)
	}
	assert.True(t, IsUUID("abcdef01-2345-6789-abcd-ef0123456789"))
	assert.False(t, IsUUID("abcdef0123456789abcdef0123456789"))
	assert.False(t, IsUUID("not-a-uuid"))
}
