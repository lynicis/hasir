import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import * as connectQuery from "@connectrpc/connect-query";
import { render, screen } from "@testing-library/react";
import * as nextNavigation from "next/navigation";

import * as registryStoreModule from "@/stores/registry-store";
import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import RepositorySettingsContent from "./repository-settings-content";

let useParamsSpy: ReturnType<typeof spyMethod>;
let useRouterSpy: ReturnType<typeof spyMethod>;
let useQuerySpy: ReturnType<typeof spyMethod>;
let useClientSpy: ReturnType<typeof spyMethod>;
let useRegistryStoreSpy: ReturnType<typeof spyMethod>;

const mockRefetch = vi.fn();
const mockPush = vi.fn();
const mockInvalidateRepositories = vi.fn();

describe("RepositorySettingsContent", () => {
  beforeEach(() => {
    mockRefetch.mockReset();
    mockPush.mockReset();
    mockInvalidateRepositories.mockReset();

    useParamsSpy = spyMethod(nextNavigation, "useParams");
    useParamsSpy.spy.mockReturnValue({ repositoryId: "repo-123" } as never);
    useRouterSpy = spyMethod(nextNavigation, "useRouter");
    useRouterSpy.spy.mockReturnValue({ push: mockPush } as never);
    useQuerySpy = spyMethod(connectQuery, "useQuery");
    useQuerySpy.spy.mockReturnValue({
      data: {
        id: "repo-123",
        name: "test-repo",
        visibility: 1,
      },
      isLoading: false,
      error: null,
      refetch: mockRefetch,
    } as never);
    useClientSpy = spyMethod(useClientModule, "useClient");
    useClientSpy.spy.mockReturnValue({
      updateRepository: vi.fn(),
      deleteRepository: vi.fn(),
    } as never);
    useRegistryStoreSpy = spyMethod(registryStoreModule, "useRegistryStore");
    useRegistryStoreSpy.spy.mockImplementation(((
      selector: (state: unknown) => unknown
    ) =>
      selector({
        organizationsVersion: 0,
        repositoriesVersion: 0,
        invalidateOrganizations: vi.fn(),
        invalidateRepositories: mockInvalidateRepositories,
      })) as never);
  });

  afterEach(() => {
    useParamsSpy.restore();
    useRouterSpy.restore();
    useQuerySpy.restore();
    useClientSpy.restore();
    useRegistryStoreSpy.restore();
  });
  it("renders the repository settings form", () => {
    render(<RepositorySettingsContent />);

    expect(screen.getByText("General Settings")).toBeInTheDocument();
  });

  it("renders the Danger Zone card", () => {
    render(<RepositorySettingsContent />);

    expect(screen.getByText("Danger Zone")).toBeInTheDocument();
    expect(
      screen.getByText(/irreversible and destructive actions/i)
    ).toBeInTheDocument();
  });

  it("renders the delete repository section", () => {
    render(<RepositorySettingsContent />);

    expect(
      screen.getByText(/delete this repository/i)
    ).toBeInTheDocument();
    expect(
      screen.getByText(/once deleted, this repository and all its data cannot be recovered/i)
    ).toBeInTheDocument();
  });

  it("renders the delete repository button", () => {
    render(<RepositorySettingsContent />);

    expect(
      screen.getByRole("button", { name: /delete repository/i })
    ).toBeInTheDocument();
  });


});
