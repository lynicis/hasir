import {
  CachedPackageSchema,
  CachedPackageSource,
  CachedPackageStatus,
  RepositorySchema,
} from "@hasir/proto/gen/js/registry/v1/registry_pb"
import { getRepositoryCachedPackages } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import { getMembers } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery"
import { act, fireEvent, render, screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test"
import { timestampFromDate } from "@bufbuild/protobuf/wkt"
import { Role } from "@hasir/proto/gen/js/shared/role_pb"
import * as connectQuery from "@connectrpc/connect-query"
import userEvent from "@testing-library/user-event"
import { ConnectError } from "@connectrpc/connect"
import { create } from "@bufbuild/protobuf"
import { toast } from "sonner"

import { ResourceAddressProvider } from "@/lib/resource-address"
import { RepositoryContext } from "@/lib/repository-context"
import * as useClientModule from "@/lib/use-client"

import RepositoryCachedPackagesContent from "./repository-cached-packages-content"

function spyMethod<T extends object, K extends keyof T>(target: T, key: K) {
  const current = target[key] as {
    getMockImplementation?: () => ((...args: unknown[]) => unknown) | undefined
  }
  const previous = current?.getMockImplementation?.()
  const spy = vi.spyOn(target, key as never)
  spy.mockClear()
  return {
    spy,
    restore() {
      spy.mockClear()
      // In Bun, spyOn() on an existing mock() returns the same mock instance,
      // and mockRestore() clears its implementation instead of restoring it.
      if (previous) spy.mockImplementation(previous as never)
      else spy.mockRestore()
    },
  }
}

const client = {
  cacheRepositoryPackage: vi.fn(),
  refreshRepositoryCachedPackage: vi.fn(),
  deleteRepositoryCachedPackage: vi.fn(),
}
let querySpy: ReturnType<typeof spyMethod>
let queries: ReturnType<typeof spyMethod>["spy"]
let useClientSpy: ReturnType<typeof spyMethod>
let toastSuccessSpy: ReturnType<typeof spyMethod>
let toastErrorSpy: ReturnType<typeof spyMethod>
let feedback: {
  success: ReturnType<typeof spyMethod>["spy"]
  error: ReturnType<typeof spyMethod>["spy"]
}

const repositoryId = "repo-id"
const organizationId = "org-id"
const email = "member@example.org"
const moduleName = "buf.build/googleapis/googleapis"
const synced = new Date("2026-03-01T12:00:00Z")
const entry = create(CachedPackageSchema, {
  id: "pin-id",
  repositoryId,
  moduleName,
  ref: "main",
  commit: "abcdef0123456789",
  source: CachedPackageSource.MANUAL,
  status: CachedPackageStatus.CACHED,
  lastSyncedAt: timestampFromDate(synced),
  transitiveDeps: [
    {
      name: "buf.build/bufbuild/protovalidate",
      commit: "555555555",
      digest: "b5:1",
    },
  ],
})
const refetch = vi.fn()
let role: Role
let packages: (typeof entry)[]
let loading: boolean
let queryError: Error | null

function renderCache(managedByBuf = true) {
  const repository = create(RepositorySchema, {
    id: repositoryId,
    organizationId,
    managedByBuf,
  })
  return render(
    <ResourceAddressProvider
      value={{ repositoryBasePath: "/repositories/acme/service" }}
    >
      <RepositoryContext.Provider
        value={{ repository, isLoading: false, error: null }}
      >
        <RepositoryCachedPackagesContent />
      </RepositoryContext.Provider>
    </ResourceAddressProvider>
  )
}

beforeEach(() => {
  role = Role.OWNER
  packages = [entry]
  loading = false
  queryError = null
  globalThis.__sessionMock = () => ({
    session: { user: { id: "member", email } },
    loading: false,
    refreshSession: async () => {},
  })
  for (const fn of Object.values(client)) fn.mockReset().mockResolvedValue({})
  refetch.mockReset().mockResolvedValue({})
  useClientSpy = spyMethod(useClientModule, "useClient")
  useClientSpy.spy.mockReturnValue(client as never)
  toastSuccessSpy = spyMethod(toast, "success")
  toastErrorSpy = spyMethod(toast, "error")
  toastSuccessSpy.spy.mockImplementation(() => "" as never)
  toastErrorSpy.spy.mockImplementation(() => "" as never)
  feedback = {
    success: toastSuccessSpy.spy,
    error: toastErrorSpy.spy,
  }
  querySpy = spyMethod(connectQuery, "useQuery")
  queries = querySpy.spy
  queries.mockImplementation(((method: unknown) => {
    if (method === getMembers)
      return {
        data: {
          members: [
            { email: "other@example.org", role: Role.OWNER },
            { email, role },
          ],
        },
      }
    if (method === getRepositoryCachedPackages)
      return {
        data: { packages },
        isLoading: loading,
        error: queryError,
        refetch,
      }
    throw new Error("Unexpected query")
  }) as never)
})

afterEach(() => {
  querySpy.restore()
  useClientSpy.restore()
  toastSuccessSpy.restore()
  toastErrorSpy.restore()
})

describe("RepositoryCachedPackagesContent", () => {
  it("scopes queries to resolved IDs and expands the owner's dependency pins", async () => {
    const user = userEvent.setup()
    renderCache()
    expect(queries).toHaveBeenCalledWith(
      getMembers,
      { id: organizationId },
      expect.anything()
    )
    expect(queries).toHaveBeenCalledWith(
      getRepositoryCachedPackages,
      { repositoryId },
      expect.anything()
    )
    expect(screen.getByText("Cached Remote Packages")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Cache Package" })).toBeEnabled()
    const table = within(screen.getByRole("table"))
    for (const text of [moduleName, "main", "abcdef0", "Manual", "Cached"])
      expect(table.getByText(text)).toBeInTheDocument()
    expect(table.getByText(synced.toLocaleString())).toHaveAttribute(
      "datetime",
      synced.toISOString()
    )
    expect(table.queryByText(/protovalidate/)).not.toBeInTheDocument()
    await user.click(table.getByRole("button", { name: /1 dependency/ }))
    expect(await table.findByText(/protovalidate · 5555555/)).toBeVisible()
  })

  it.each([Role.READER, Role.AUTHOR, Role.UNSPECIFIED])(
    "shows read-only rows for role %s",
    (memberRole) => {
      role = memberRole
      packages = [
        create(CachedPackageSchema, {
          ...entry,
          source: CachedPackageSource.SEEDED,
          status: CachedPackageStatus.FAILED,
          errorMessage: "Digest mismatch",
        }),
        create(CachedPackageSchema, {
          id: "auto",
          moduleName: "buf.build/acme/auto",
          source: CachedPackageSource.AUTO,
          status: CachedPackageStatus.SYNCING,
        }),
      ]
      renderCache()
      for (const text of [
        "Failed",
        "Seeded",
        "Digest mismatch",
        "Auto",
        "Syncing",
        "0 dependencies",
        "Never",
      ])
        expect(screen.getByText(text)).toBeInTheDocument()
      expect(
        screen.queryByRole("button", { name: /cache package|refresh|remove/i })
      ).not.toBeInTheDocument()
    }
  )

  it("links non-Buf repositories to their settings without making cache requests", () => {
    renderCache(false)
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Buf-managed repositories"
    )
    expect(
      screen.getByRole("link", { name: "Repository Settings" })
    ).toHaveAttribute("href", "/repositories/acme/service/settings")
    expect(queries).not.toHaveBeenCalled()
  })

  it("shows loading and retry rather than a misleading empty list", async () => {
    const user = userEvent.setup()
    loading = true
    const view = renderCache()
    expect(screen.getByRole("status")).toBeInTheDocument()
    view.unmount()
    loading = false
    queryError = new Error("Unavailable")
    renderCache()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(refetch).toHaveBeenCalledTimes(1)
  })

  it("adds to an empty repository, cancels removal, then removes the confirmed pin", async () => {
    const user = userEvent.setup()
    packages = []
    refetch
      .mockImplementationOnce(async () => {
        packages = [entry]
      })
      .mockImplementationOnce(async () => {
        packages = []
      })
    renderCache()
    expect(screen.getByText("No cached packages")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Cache Package" }))
    const dialog = within(await screen.findByRole("dialog"))
    await user.type(dialog.getByLabelText("Module name"), moduleName)
    await user.type(dialog.getByLabelText("Ref (optional)"), "main")
    await user.click(dialog.getByRole("button", { name: "Cache Package" }))
    expect(client.cacheRepositoryPackage).toHaveBeenCalledWith({
      repositoryId,
      moduleName,
      ref: "main",
    })
    expect(feedback.success).toHaveBeenCalledWith("Package cached")
    expect(await screen.findByText(moduleName)).toBeVisible()
    await user.click(screen.getByRole("button", { name: /Remove buf/ }))
    await user.click(
      within(await screen.findByRole("alertdialog")).getByText("Cancel")
    )
    expect(client.deleteRepositoryCachedPackage).not.toHaveBeenCalled()
    await user.click(screen.getByRole("button", { name: /Remove buf/ }))
    await user.click(
      within(await screen.findByRole("alertdialog")).getByText("Remove Package")
    )
    expect(client.deleteRepositoryCachedPackage).toHaveBeenCalledWith({
      repositoryId,
      packageId: entry.id,
    })
    expect(await screen.findByText("No cached packages")).toBeVisible()
    expect(feedback.success).toHaveBeenCalledWith("Package removed")
    expect(refetch).toHaveBeenCalledTimes(2)
  })

  it("disables refresh while it is in flight and refetches after success", async () => {
    const deferred = Promise.withResolvers<void>()
    client.refreshRepositoryCachedPackage.mockReturnValueOnce(deferred.promise)
    renderCache()
    const button = screen.getByRole("button", { name: /Refresh buf/ })
    fireEvent.click(button)
    expect(client.refreshRepositoryCachedPackage).toHaveBeenCalledWith({
      repositoryId,
      packageId: entry.id,
    })
    expect(button).toBeDisabled()
    expect(within(button).getByRole("status")).toBeInTheDocument()
    expect(refetch).not.toHaveBeenCalled()
    await act(async () => {
      deferred.resolve()
    })
    expect(button).toBeEnabled()
    expect(refetch).toHaveBeenCalledTimes(1)
    expect(feedback.success).toHaveBeenCalledWith("Package refreshed")
  })

  it("retains the add form and displays the server error when caching without a ref fails", async () => {
    const user = userEvent.setup()
    client.cacheRepositoryPackage.mockRejectedValueOnce(
      new ConnectError("Module not found")
    )
    renderCache()
    await user.click(screen.getByRole("button", { name: "Cache Package" }))
    const dialog = within(await screen.findByRole("dialog"))
    await user.type(dialog.getByLabelText("Module name"), moduleName)
    await user.click(dialog.getByRole("button", { name: "Cache Package" }))
    expect(client.cacheRepositoryPackage).toHaveBeenCalledWith({
      repositoryId,
      moduleName,
      ref: "",
    })
    expect(feedback.error).toHaveBeenCalledWith("Module not found")
    expect(dialog.getByLabelText("Module name")).toHaveValue(moduleName)
    expect(refetch).not.toHaveBeenCalled()
  })
})
