import { getRepositories } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test"
import * as connectQuery from "@connectrpc/connect-query"
import { render, screen } from "@testing-library/react"
import * as navigation from "next/navigation"

import * as registryStoreModule from "@/stores/registry-store"
import * as useClientModule from "@/lib/use-client"
import { spyMethod } from "@/test/spy-method"

import OrganizationRepositoriesContent from "./organization-repositories-content"

const mockRefetch = vi.fn()
const mockPush = vi.fn()
const mockInvalidateRepositories = vi.fn()
const mockDeleteRepository = vi.fn()

let useParamsSpy: ReturnType<typeof spyMethod>
let useRouterSpy: ReturnType<typeof spyMethod>
let useSearchParamsSpy: ReturnType<typeof spyMethod>
let useQuerySpy: ReturnType<typeof spyMethod>
let useClientSpy: ReturnType<typeof spyMethod>
let useRegistryStoreSpy: ReturnType<typeof spyMethod>

describe("OrganizationRepositoriesContent", () => {
  beforeEach(() => {
    mockRefetch.mockReset()
    mockPush.mockReset()
    mockInvalidateRepositories.mockReset()
    mockDeleteRepository.mockReset()

    useParamsSpy = spyMethod(navigation, "useParams")
    useParamsSpy.spy.mockReturnValue({ id: "org-123" } as never)
    useRouterSpy = spyMethod(navigation, "useRouter")
    useRouterSpy.spy.mockReturnValue({ push: mockPush } as never)
    useSearchParamsSpy = spyMethod(navigation, "useSearchParams")
    useSearchParamsSpy.spy.mockReturnValue(new URLSearchParams() as never)

    useQuerySpy = spyMethod(connectQuery, "useQuery")
    useQuerySpy.spy.mockImplementation(((schema: unknown) => {
      if (schema === getRepositories) {
        return {
          data: {
            repositories: [
              {
                id: "repo-1",
                name: "payments",
                visibility: 1,
                slug: "payments",
                organizationSlug: "acme",
              },
            ],
            totalPage: 1,
            nextPage: 1,
          },
          isLoading: false,
          error: null,
          refetch: mockRefetch,
        }
      }
      return { data: null, isLoading: false, error: null }
    }) as never)

    useClientSpy = spyMethod(useClientModule, "useClient")
    useClientSpy.spy.mockReturnValue({
      deleteRepository: mockDeleteRepository,
    } as never)

    useRegistryStoreSpy = spyMethod(registryStoreModule, "useRegistryStore")
    useRegistryStoreSpy.spy.mockImplementation(((
      selector: (state: unknown) => unknown
    ) =>
      selector({
        organizationsVersion: 0,
        repositoriesVersion: 0,
        invalidateOrganizations: vi.fn(),
        invalidateRepositories: mockInvalidateRepositories,
      })) as never)
  })

  afterEach(() => {
    useParamsSpy.restore()
    useRouterSpy.restore()
    useSearchParamsSpy.restore()
    useQuerySpy.restore()
    useClientSpy.restore()
    useRegistryStoreSpy.restore()
  })
  it("renders the page heading", () => {
    render(<OrganizationRepositoriesContent />)

    expect(
      screen.getByRole("heading", { name: /repository settings/i })
    ).toBeInTheDocument()
  })

  it("renders the page description", () => {
    render(<OrganizationRepositoriesContent />)

    expect(
      screen.getAllByText(/manage organization repositories/i)[0]
    ).toBeInTheDocument()
  })

  it("renders the repositories list", () => {
    render(<OrganizationRepositoriesContent />)

    expect(screen.getByText("Repositories")).toBeInTheDocument()
  })

  it("links repository rows to readable addresses", () => {
    render(<OrganizationRepositoriesContent />)

    expect(screen.getByText("payments").closest("a")).toHaveAttribute(
      "href",
      "/repositories/acme/payments"
    )
  })
})
