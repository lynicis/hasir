"use client"

import {
  BookMarked,
  Building2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Globe,
  Lock,
  Settings,
} from "lucide-react"
import { getOrganizations } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery"
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from "@hasir/ui/components/popover"
import { getRepositories } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import { Empty, EmptyTitle } from "@hasir/ui/components/empty"
import { Pagination } from "@hasir/ui/components/pagination"
import { useIsMobile } from "@hasir/ui/hooks/use-mobile"
import { Skeleton } from "@hasir/ui/components/skeleton"
import { useQuery } from "@connectrpc/connect-query"
import { Button } from "@hasir/ui/components/button"
import { Badge } from "@hasir/ui/components/badge"
import { useEffect, useState } from "react"
import { cn } from "@hasir/ui/lib/utils"
import { toast } from "sonner"
import Link from "next/link"

import { organizationPath, repositoryPath } from "@/lib/resource-paths"
import { reverseVisibilityMapper } from "@/lib/visibility-mapper"
import { useRegistryStore } from "@/stores/registry-store"
import { customRetry } from "@/lib/query-retry"
import { isNotFoundError } from "@/lib/utils"

const PAGE_LIMIT = 5

type OrganizationFilter = { id: string; name: string }

export function Dashboard() {
  const isMobile = useIsMobile()
  const [pickerOpen, setPickerOpen] = useState(false)
  const [activeOrg, setActiveOrg] = useState<OrganizationFilter>()
  const [orgPage, setOrgPage] = useState(1)
  const [repoPage, setRepoPage] = useState(1)
  const organizationsVersion = useRegistryStore(
    (state) => state.organizationsVersion
  )
  const repositoriesVersion = useRegistryStore(
    (state) => state.repositoriesVersion
  )

  const {
    data: organizations,
    isLoading: isLoadingOrganizations,
    error: organizationsError,
    refetch: refetchOrganizations,
  } = useQuery(
    getOrganizations,
    {
      pagination: { page: orgPage, pageLimit: PAGE_LIMIT },
    },
    { retry: customRetry }
  )

  const {
    data: repositoriesData,
    isLoading: isLoadingRepositories,
    error: repositoriesError,
    refetch: refetchRepositories,
  } = useQuery(
    getRepositories,
    {
      pagination: { page: repoPage, pageLimit: PAGE_LIMIT },
      ...(activeOrg && { organizationId: activeOrg.id }),
    },
    { retry: customRetry }
  )

  const organizationsList = organizations?.organizations ?? []
  const repositories = repositoriesData?.repositories ?? []
  const repoTotalPages = repositoriesData?.totalPage ?? 1
  const orgFailed = organizationsError && !isNotFoundError(organizationsError)
  const repoFailed = repositoriesError && !isNotFoundError(repositoriesError)
  const activeName =
    organizationsList.find((org) => org.id === activeOrg?.id)?.name ??
    activeOrg?.name

  function selectOrganization(org?: OrganizationFilter) {
    setActiveOrg(org)
    setRepoPage(1)
    setPickerOpen(false)
  }

  useEffect(() => {
    if (orgFailed) toast.error("Error occurred while fetching organizations")
  }, [orgFailed])

  useEffect(() => {
    if (repoFailed) toast.error("Error occurred while fetching repositories")
  }, [repoFailed])

  useEffect(() => {
    if (organizationsVersion > 0) refetchOrganizations()
  }, [organizationsVersion, refetchOrganizations])

  useEffect(() => {
    if (repositoriesVersion > 0) refetchRepositories()
  }, [repositoriesVersion, refetchRepositories])

  const filters = (
    <div className="flex min-w-0 flex-col gap-1">
      <Button
        variant={activeOrg ? "ghost" : "secondary"}
        className="h-10 w-full justify-start gap-2 rounded-sm"
        aria-pressed={!activeOrg}
        onClick={() => selectOrganization()}
      >
        <Building2 data-icon="inline-start" />
        All organizations
      </Button>
      {isLoadingOrganizations ? (
        Array.from({ length: 3 }, (_, i) => (
          <Skeleton key={i} className="h-10" />
        ))
      ) : orgFailed ? (
        <p className="p-3 text-sm text-muted-foreground">
          Failed to load organizations
        </p>
      ) : organizationsList.length === 0 ? (
        <p className="p-3 text-sm text-muted-foreground">
          No organizations found
        </p>
      ) : (
        organizationsList.map((org) => (
          <div
            key={org.id}
            className={cn(
              "flex items-center rounded-sm hover:bg-accent",
              activeOrg?.id === org.id && "bg-accent"
            )}
          >
            <Button
              variant="ghost"
              className="h-10 min-w-0 flex-1 justify-start gap-2 rounded-sm"
              aria-pressed={activeOrg?.id === org.id}
              onClick={() => selectOrganization(org)}
            >
              <Building2 data-icon="inline-start" />
              <span className="truncate" title={org.name}>
                {org.name}
              </span>
            </Button>
            <Link
              href={organizationPath(org.id, org.slug)}
              aria-label={`Settings for ${org.name}`}
              title="Organization Settings"
              className="grid size-10 shrink-0 place-items-center rounded-sm text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Settings className="size-4" />
            </Link>
          </div>
        ))
      )}
      <Pagination
        currentPage={orgPage}
        totalPages={organizations?.totalPage ?? 1}
        onPageChange={setOrgPage}
        disabled={isLoadingOrganizations}
        className="mt-3 [&>ul]:flex-wrap [&>ul]:justify-center"
      />
    </div>
  )

  return (
    <div className="mx-auto grid w-full max-w-6xl grid-cols-1 gap-8 px-4 py-6 md:grid-cols-[14.25rem_minmax(0,1fr)] md:px-6 md:py-9 xl:px-0">
      {!isMobile && (
        <aside aria-label="Organizations">
          <h2 className="mb-4 flex h-9 items-center px-3 text-sm font-semibold">
            Organizations
          </h2>
          {filters}
        </aside>
      )}
      <section aria-labelledby="repositories-title" className="min-w-0">
        <div className="mb-4 flex flex-col gap-3">
          <h1
            id="repositories-title"
            className="text-2xl leading-9 font-semibold tracking-tight"
          >
            Repositories
          </h1>
          {isMobile ? (
            <Popover open={pickerOpen} onOpenChange={setPickerOpen}>
              <PopoverTrigger
                render={
                  <Button
                    variant="outline"
                    className="h-10 w-full justify-start gap-2"
                  />
                }
              >
                <Building2 data-icon="inline-start" />
                <span className="truncate">
                  {activeName ?? "All organizations"}
                </span>
                <ChevronDown data-icon="inline-end" className="ml-auto" />
              </PopoverTrigger>
              <PopoverContent
                align="start"
                className="max-h-(--available-height) w-(--anchor-width) overflow-y-auto"
              >
                <PopoverTitle className="sr-only">Organizations</PopoverTitle>
                {filters}
              </PopoverContent>
            </Popover>
          ) : (
            activeOrg && (
              <p className="text-sm wrap-anywhere text-muted-foreground">
                Showing repositories in {activeName}
              </p>
            )
          )}
        </div>
        <div className="divide-y rounded-card border bg-card">
          {isLoadingRepositories ? (
            Array.from({ length: PAGE_LIMIT }, (_, i) => (
              <div key={i} className="flex flex-col gap-2 px-5 py-4">
                <Skeleton className="h-3 w-24" />
                <Skeleton className="h-4 w-40" />
              </div>
            ))
          ) : repoFailed || !repositories.length ? (
            <Empty className="py-12">
              <EmptyTitle>
                {repoFailed
                  ? "Failed to load repositories"
                  : "No repositories found"}
              </EmptyTitle>
            </Empty>
          ) : (
            <>
              {repositories.map((repo) => {
                const visibility = reverseVisibilityMapper.get(repo.visibility)
                const isPublic = visibility === "public"
                return (
                  <Link
                    key={repo.id}
                    href={repositoryPath(
                      repo.id,
                      repo.organizationSlug,
                      repo.slug
                    )}
                    className="flex items-center gap-3 px-3 py-3.5 hover:bg-accent/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset sm:gap-4 sm:px-5"
                  >
                    <BookMarked className="size-5 shrink-0 text-muted-foreground" />
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5 wrap-anywhere">
                      {repo.organizationSlug && (
                        <span className="text-xs text-muted-foreground">
                          {repo.organizationSlug}
                        </span>
                      )}
                      <span className="font-mono text-sm font-semibold">
                        {repo.name}
                      </span>
                    </span>
                    {visibility && (
                      <Badge
                        variant="secondary"
                        className={cn(
                          "h-6 rounded-card",
                          isPublic &&
                            "bg-chart-2/10 text-teal-800 dark:text-teal-300"
                        )}
                      >
                        {isPublic ? <Globe /> : <Lock />}
                        {isPublic ? "Public" : "Private"}
                      </Badge>
                    )}
                    <ChevronRight className="hidden size-4 shrink-0 text-muted-foreground sm:block" />
                  </Link>
                )
              })}
              <footer className="flex flex-wrap items-center justify-between gap-2 px-3 py-3 text-xs text-muted-foreground sm:px-5 sm:text-sm">
                <span>
                  {repositories.length}{" "}
                  {repositories.length === 1 ? "repository" : "repositories"} on
                  this page
                </span>
                {repoTotalPages > 1 && (
                  <nav
                    className="flex items-center gap-2"
                    aria-label="Repository pages"
                  >
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label="Previous repository page"
                      disabled={repoPage === 1}
                      onClick={() => setRepoPage(repoPage - 1)}
                    >
                      <ChevronLeft />
                    </Button>
                    <span className="tabular-nums">
                      {repoPage} of {repoTotalPages}
                    </span>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label="Next repository page"
                      disabled={repoPage >= repoTotalPages}
                      onClick={() => setRepoPage(repoPage + 1)}
                    >
                      <ChevronRight />
                    </Button>
                  </nav>
                )}
              </footer>
            </>
          )}
        </div>
      </section>
    </div>
  )
}
