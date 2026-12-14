package registry

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/authorization"
	"hasir/api/pkg/proto"
	registryv1 "hasir/proto/gen/go/registry/v1"
	"hasir/proto/gen/go/shared"
)

func TestServiceDeleteOrganizationRepositories(t *testing.T) {
	storageErr := errors.New("database unavailable")
	for _, tc := range []struct {
		name       string
		listErr    error
		deleteErr  error
		invalidDir bool
	}{
		{name: "removes organization repositories"},
		{name: "lookup failure leaves directories intact", listErr: storageErr},
		{name: "database deletion failure leaves directories intact", deleteErr: storageErr},
		{name: "cleanup failure still removes other available directories", invalidDir: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := NewMockRepository(gomock.NewController(t))
			svc := &service{repository: repo}
			ctx := context.Background()
			root := t.TempDir()
			first := filepath.Join(root, "first")
			second := filepath.Join(root, "second")
			unrelated := filepath.Join(root, "unrelated")
			for _, path := range []string{first, second, unrelated} {
				require.NoError(t, os.Mkdir(path, 0o750))
				require.NoError(t, os.WriteFile(filepath.Join(path, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600))
			}

			repos := []RepositoryDTO{{Id: "first", Path: first}, {Id: "second", Path: second}}
			if tc.invalidDir {
				// NUL makes removal fail even when the tests run with elevated permissions.
				repos[1].Path += "\x00"
			}
			if tc.listErr != nil {
				repo.EXPECT().GetRepositoriesByOrganizationId(ctx, "org").Return(nil, tc.listErr)
			} else {
				gomock.InOrder(
					repo.EXPECT().GetRepositoriesByOrganizationId(ctx, "org").Return(&repos, nil),
					repo.EXPECT().DeleteRepositoriesByOrganizationId(ctx, "org").Return(tc.deleteErr),
				)
			}

			err := svc.DeleteRepositoriesByOrganization(ctx, "org")
			require.FileExists(t, filepath.Join(unrelated, "HEAD"))
			switch {
			case tc.listErr != nil || tc.deleteErr != nil:
				require.ErrorIs(t, err, storageErr)
				require.FileExists(t, filepath.Join(first, "HEAD"))
				require.FileExists(t, filepath.Join(second, "HEAD"))
			case tc.invalidDir:
				require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
				require.ErrorContains(t, err, "failed to remove repository directory")
				require.NoDirExists(t, first)
				require.FileExists(t, filepath.Join(second, "HEAD"))
			default:
				require.NoError(t, err)
				require.NoDirExists(t, first)
				require.NoDirExists(t, second)
			}
		})
	}
}

func TestServiceOrganizationRepositoryList(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	roles := authorization.NewMockMemberRoleChecker(ctrl)
	svc := &service{repository: repo, orgRepo: roles}
	ctx := testAuthInterceptor("user")
	org := "org"
	repos := []RepositoryDTO{
		{Id: "orders", Name: "Orders", Slug: "order-api", OrganizationSlug: "acme", Visibility: proto.VisibilityPrivate, ManagedByBuf: true},
		{Id: "billing", Name: "Billing", Slug: "billing-api", OrganizationSlug: "acme", Visibility: proto.VisibilityPublic},
		{Id: "shipping", Name: "Shipping", Slug: "shipping-api", OrganizationSlug: "acme", Visibility: proto.VisibilityPrivate},
	}
	prefs := map[string][]SdkPreferencesDTO{
		"billing": {{Sdk: SdkGoGrpc, Status: true}},
		"orders":  {{Sdk: SdkGoConnectRpc, Status: true}, {Sdk: SdkJsBufbuildEs, Status: false}},
	}
	roles.EXPECT().GetMemberRole(ctx, org, "user").Return(authorization.MemberRoleReader, nil)
	repo.EXPECT().GetRepositoriesByUserAndOrganizationCount(ctx, "user", org).Return(8, nil)
	repo.EXPECT().GetRepositoriesByUserAndOrganization(ctx, "user", org, 2, 3).Return(&repos, nil)
	repo.EXPECT().GetSdkPreferencesByRepositoryIds(ctx, []string{"orders", "billing", "shipping"}).Return(prefs, nil)

	resp, err := svc.GetRepositories(ctx, &org, 2, 3)
	require.NoError(t, err)
	require.EqualValues(t, 3, resp.GetNextPage())
	require.EqualValues(t, 3, resp.GetTotalPage())
	list := resp.GetRepositories()
	require.Len(t, list, 3)
	require.Equal(t, "orders", list[0].GetId())
	require.Equal(t, "order-api", list[0].GetSlug())
	require.Equal(t, "acme", list[0].GetOrganizationSlug())
	require.Equal(t, shared.Visibility_VISIBILITY_PRIVATE, list[0].GetVisibility())
	require.True(t, list[0].GetManagedByBuf())
	orderPrefs := list[0].GetSdkPreferences()
	require.Len(t, orderPrefs, 2)
	require.Equal(t, registryv1.SDK_SDK_GO_CONNECTRPC, orderPrefs[0].GetSdk())
	require.True(t, orderPrefs[0].GetStatus())
	require.Equal(t, registryv1.SDK_SDK_JS_BUFBUILD_ES, orderPrefs[1].GetSdk())
	require.False(t, orderPrefs[1].GetStatus())
	require.Equal(t, "billing", list[1].GetId())
	require.Equal(t, shared.Visibility_VISIBILITY_PUBLIC, list[1].GetVisibility())
	billingPrefs := list[1].GetSdkPreferences()
	require.Len(t, billingPrefs, 1)
	require.Equal(t, registryv1.SDK_SDK_GO_GRPC, billingPrefs[0].GetSdk())
	require.True(t, billingPrefs[0].GetStatus())
	require.Equal(t, "shipping", list[2].GetId())
	require.Empty(t, list[2].GetSdkPreferences())
}

func TestServiceRepositoryReadPreferenceFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	roles := authorization.NewMockMemberRoleChecker(ctrl)
	svc := &service{repository: repo, orgRepo: roles}
	ctx := testAuthInterceptor("user")
	storageErr := errors.New("could not read SDK preferences")
	repo.EXPECT().GetRepositoryById(ctx, "orders").Return(&RepositoryDTO{Id: "orders", OrganizationId: "org"}, nil)
	roles.EXPECT().GetMemberRole(ctx, "org", "user").Return(authorization.MemberRoleReader, nil)
	repo.EXPECT().GetSdkPreferences(ctx, "orders").Return(nil, storageErr)

	res, err := svc.GetRepository(ctx, &registryv1.GetRepositoryRequest{Id: "orders"})
	require.ErrorIs(t, err, storageErr)
	require.Nil(t, res)
}
