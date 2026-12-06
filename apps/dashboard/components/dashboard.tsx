"use client"

import { getOrganizations } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery"
import { getRepositories } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import { Card, CardHeader, CardTitle } from "@hasir/ui/components/card"
import { Pagination } from "@hasir/ui/components/pagination"
import { Skeleton } from "@hasir/ui/components/skeleton"
import { useQuery } from "@connectrpc/connect-query"
import { useEffect, useMemo, useState } from "react"
import { Settings } from "lucide-react"
import { toast } from "sonner"
import Link from "next/link"

import { OrganizationDialogForm } from "@/components/organization-dialog-form"
import { reverseVisibilityMapper } from "@/lib/visibility-mapper"
import { useRegistryStore } from "@/stores/registry-store"
import { customRetry } from "@/lib/query-retry"
import { organizationPath, repositoryPath } from "@/lib/resource-paths"
import { isNotFoundError } from "@/lib/utils"

const DEFAULT_PAGINATION = {
  page: 1,
  pageLimit: 5,
}

export function Dashboard() {
  const [activeOrgId, setActiveOrgId] = useState<string | "all">("all")
  const [isCreateOrgDialogOpen, setIsCreateOrgDialogOpen] = useState(false)
  const [orgPage, setOrgPage] = useState(DEFAULT_PAGINATION.page)
  const [repoPage, setRepoPage] = useState(1)

  const organizationsVersion = useRegistryStore(
    (state) => state.organizationsVersion
  )
  const repositoriesVersion = useRegistryStore(
    (state) => state.repositoriesVersion
  )

  const organizationsQueryParams = useMemo(
    () => ({
      pagination: {
        page: orgPage,
        pageLimit: DEFAULT_PAGINATION.pageLimit,
      },
    }),
    [orgPage]
  )

  const repositoriesQueryParams = useMemo(
    () =>
      activeOrgId === "all"
        ? {
            pagination: {
              page: repoPage,
              pageLimit: DEFAULT_PAGINATION.pageLimit,
            },
          }
        : {
            pagination: {
              page: repoPage,
              pageLimit: DEFAULT_PAGINATION.pageLimit,
            },
            organizationId: activeOrgId,
          },
    [activeOrgId, repoPage]
  )

  const {
    data: organizations,
    isLoading: isLoadingOrganizations,
    error: organizationsError,
    refetch: refetchOrganizations,
  } = useQuery(getOrganizations, organizationsQueryParams, {
    retry: customRetry,
  })

  const {
    data: repositoriesData,
    isLoading: isLoadingRepositories,
    error: repositoriesError,
    refetch: refetchRepositories,
  } = useQuery(getRepositories, repositoriesQueryParams, {
    retry: customRetry,
  })

  const organizationsList = organizations?.organizations ?? []
  const repositoriesList = repositoriesData?.repositories ?? []
  const orgTotalPages = organizations?.totalPage ?? 1
  const repoTotalPages = repositoriesData?.totalPage ?? 1

  const handleOrgChange = (orgId: string | "all") => {
    setActiveOrgId(orgId)
    setRepoPage(1)
  }

  useEffect(() => {
    if (organizationsError && !isNotFoundError(organizationsError)) {
      toast.error("Error occurred while fetching organizations")
    }
  }, [organizationsError])

  useEffect(() => {
    if (repositoriesError && !isNotFoundError(repositoriesError)) {
      toast.error("Error occurred while fetching repositories")
    }
  }, [repositoriesError])

  useEffect(() => {
    if (organizationsVersion > 0) {
      refetchOrganizations()
    }
  }, [organizationsVersion, refetchOrganizations])

  useEffect(() => {
    if (repositoriesVersion > 0) {
      refetchRepositories()
    }
  }, [repositoriesVersion, refetchRepositories])

  return (
    <div className="min-h-[calc(100vh-4.5rem)] bg-background px-6 py-6">
      <div className="mx-auto flex h-full w-full max-w-6xl flex-col gap-6">
        <main className="grid min-h-0 flex-1 grid-cols-[260px_minmax(0,1fr)] gap-6 pt-2">
          <Card className="flex h-full flex-col gap-0 overflow-hidden rounded border border-border bg-card py-0 shadow-none">
            <CardHeader className="flex shrink-0 items-center border-b border-border bg-transparent px-6 py-4">
              <CardTitle className="font-mono text-sm font-semibold tracking-[-0.02em] text-foreground">
                Your organizations
              </CardTitle>
            </CardHeader>
            <div className="min-h-0 flex-1 overflow-y-auto px-6 py-4">
              <div className="space-y-2">
                <button
                  type="button"
                  onClick={() => handleOrgChange("all")}
                  className={`flex w-full items-center justify-between rounded-none px-3 py-2.5 text-sm transition-all duration-200 active:translate-y-[0.5px] active:scale-[0.99] ${
                    activeOrgId === "all"
                      ? "bg-accent font-medium text-accent-foreground"
                      : "hover:bg-accent/80 hover:text-accent-foreground"
                  }`}
                >
                  <span>All organizations</span>
                </button>
                {isLoadingOrganizations ? (
                  Array.from({ length: 3 }).map((_, i) => (
                    <div
                      key={i}
                      className="flex w-full items-center rounded-none px-3 py-2.5"
                    >
                      <Skeleton className="h-4 w-24" />
                    </div>
                  ))
                ) : organizationsError &&
                  !isNotFoundError(organizationsError) ? (
                  <div className="flex flex-col items-center justify-center space-y-3 py-6">
                    <div className="text-xs text-muted-foreground">
                      Failed to load organizations
                    </div>
                  </div>
                ) : organizationsList.length === 0 &&
                  organizationsError &&
                  isNotFoundError(organizationsError) ? (
                  <div className="flex items-center justify-center py-6 text-xs text-muted-foreground">
                    No organizations found
                  </div>
                ) : (
                  organizationsList.map((org) => {
                    const isActive = activeOrgId === org.id
                    return (
                      <div
                        key={org.id}
                        className={`group flex items-center justify-between rounded-none text-sm transition-all duration-200 ${
                          isActive
                            ? "bg-accent font-medium text-accent-foreground"
                            : "hover:bg-accent/80 hover:text-accent-foreground"
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => handleOrgChange(org.id)}
                          className="flex-1 truncate px-3 py-2.5 text-left font-mono transition-opacity active:opacity-70"
                        >
                          {org.name}
                        </button>
                        <Link
                          href={organizationPath(org.id, org.slug)}
                          className={`mr-2 rounded-md p-1.5 text-muted-foreground transition-all duration-200 hover:bg-background/50 hover:text-foreground ${
                            isActive
                              ? "opacity-100"
                              : "opacity-0 group-hover:opacity-100 focus:opacity-100"
                          }`}
                          title="Organization Settings"
                        >
                          <Settings className="size-3.5 transition-transform duration-500 hover:rotate-45" />
                          <span className="sr-only">Settings</span>
                        </Link>
                      </div>
                    )
                  })
                )}
              </div>
            </div>
            <Pagination
              currentPage={orgPage}
              totalPages={orgTotalPages}
              onPageChange={setOrgPage}
              disabled={isLoadingOrganizations}
              className="shrink-0 px-6 pb-4"
            />
          </Card>
          <Card className="flex h-full flex-col gap-0 overflow-hidden rounded border border-border bg-card py-0 shadow-none">
            <CardHeader className="flex shrink-0 items-center justify-between border-b border-border bg-transparent px-6 py-4">
              <div className="space-y-0.5">
                <CardTitle className="font-mono text-sm font-semibold tracking-[-0.02em] text-foreground">
                  Repositories
                </CardTitle>
                {activeOrgId !== "all" && (
                  <p className="text-xs text-muted-foreground">
                    Showing repositories in{" "}
                    {
                      organizationsList.find(
                        (organization) => organization.id === activeOrgId
                      )?.name
                    }
                  </p>
                )}
              </div>
              {isLoadingRepositories ? (
                <Skeleton className="h-4 w-12 bg-secondary/70" />
              ) : (
                <span className="font-mono text-xs text-muted-foreground tabular-nums">
                  {repositoriesList.length} repos
                </span>
              )}
            </CardHeader>
            <div className="min-h-0 flex-1 overflow-y-auto px-6 py-4">
              <div className="space-y-2.5">
                {isLoadingRepositories ? (
                  Array.from({ length: 5 }).map((_, i) => (
                    <div
                      key={i}
                      className="flex items-center justify-between rounded-none border border-border/60 bg-card px-4 py-3"
                    >
                      <Skeleton className="h-5 w-32" />
                    </div>
                  ))
                ) : repositoriesList.length === 0 ? (
                  <div className="flex items-center justify-center py-12 text-sm text-muted-foreground">
                    No repositories found
                  </div>
                ) : (
                  repositoriesList.map((repo) => {
                    const visibility = reverseVisibilityMapper.get(
                      repo.visibility
                    )
                    return (
                      <Link
                        href={repositoryPath(
                          repo.id,
                          repo.organizationSlug,
                          repo.slug
                        )}
                        key={repo.id}
                        className="flex items-center justify-between rounded-none border border-border/65 bg-card px-4 py-3 text-sm transition-all duration-200 hover:border-primary/30 hover:bg-accent/60 active:translate-y-[0.5px] active:scale-[0.99]"
                      >
                        <div className="flex items-center gap-2">
                          <span className="font-mono font-medium">
                            {repo.name}
                          </span>
                          {visibility && (
                            <span
                              className={`rounded-none px-2 py-0.5 font-mono text-xs tracking-wider uppercase transition-colors ${
                                visibility === "public"
                                  ? "bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
                                  : "bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300"
                              }`}
                            >
                              {visibility}
                            </span>
                          )}
                        </div>
                      </Link>
                    )
                  })
                )}
              </div>
            </div>
            <Pagination
              currentPage={repoPage}
              totalPages={repoTotalPages}
              onPageChange={setRepoPage}
              disabled={isLoadingRepositories}
              className="shrink-0 px-6 pb-4"
            />
          </Card>
        </main>
      </div>

      <OrganizationDialogForm
        open={isCreateOrgDialogOpen}
        onOpenChange={setIsCreateOrgDialogOpen}
        onCancel={() => setIsCreateOrgDialogOpen(false)}
      />
    </div>
  )
}
