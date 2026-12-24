import type { Repository } from "@hasir/proto/gen/js/registry/v1/registry_pb";

import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import * as connectQuery from "@connectrpc/connect-query";
import { render, screen } from "@testing-library/react";
import * as nextNavigation from "next/navigation";

import { RepositoryContext } from "@/lib/repository-context";
import { spyMethod } from "@/test/spy-method";

import RepositoryDocumentationContent from "./repository-documentation-content";

let useParamsSpy: ReturnType<typeof spyMethod>;
let useQuerySpy: ReturnType<typeof spyMethod>;

const mockFetch = vi.fn();

function renderWithContext(
  ui: React.ReactElement,
  repository?: Partial<Repository>
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const value = {
    repository: {
      id: "repo-123",
      name: "Test Repository",
      organizationId: "org-456",
      visibility: 0,
      sdkPreferences: [],
      ...repository,
    } as Repository,
    isLoading: false,
    error: null,
    refetch: vi.fn(),
  };

  return render(
    <QueryClientProvider client={queryClient}>
      <RepositoryContext.Provider value={value}>{ui}</RepositoryContext.Provider>
    </QueryClientProvider>
  );
}

describe("RepositoryDocumentationContent", () => {
  beforeEach(() => {
    useParamsSpy = spyMethod(nextNavigation, "useParams");
    useParamsSpy.spy.mockReturnValue({ repositoryId: "repo-123" } as never);
    useQuerySpy = spyMethod(connectQuery, "useQuery");
    useQuerySpy.spy.mockReturnValue({
      data: { id: "commit-abc123" },
      isLoading: false,
    } as never);

    mockFetch.mockReset();
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      text: async () => "# Test Docs",
    });

    (globalThis as unknown as { fetch: typeof fetch }).fetch =
      mockFetch as unknown as typeof fetch;
  });

  afterEach(() => {
    useParamsSpy.restore();
    useQuerySpy.restore();
  });

  it("renders the Documentation card title", async () => {
    renderWithContext(<RepositoryDocumentationContent />);

    expect(await screen.findByText("Documentation")).toBeInTheDocument();
  });

  it("renders the card description", async () => {
    renderWithContext(<RepositoryDocumentationContent />);

    expect(
      await screen.findByText(/view and manage repository documentation/i)
    ).toBeInTheDocument();
  });

  it("loads and renders markdown content from the docs endpoint", async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      status: 200,
      text: async () => "# Test Docs",
    });

    renderWithContext(<RepositoryDocumentationContent />);

    expect(await screen.findByText("Test Docs")).toBeInTheDocument();
    expect(mockFetch).toHaveBeenCalledWith(
      "/api/docs/org-456/repo-123/commit-abc123",
      expect.objectContaining({
        signal: expect.any(AbortSignal),
      })
    );
  });

  it("handles authentication errors", async () => {
    mockFetch.mockResolvedValueOnce({
      ok: false,
      status: 401,
      json: async () => ({ error: "Unauthenticated" }),
    });

    renderWithContext(<RepositoryDocumentationContent />);

    expect(await screen.findByText(/unauthenticated/i)).toBeInTheDocument();
  });

  it("shows a fallback message when no documentation is returned", async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      status: 200,
      text: async () => "",
    });

    renderWithContext(<RepositoryDocumentationContent />);

    expect(
      await screen.findByText(
        /no documentation is available for this repository yet/i
      )
    ).toBeInTheDocument();
  });
});
