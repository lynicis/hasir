"use client"

import {
  ArrowLeft,
  Book,
  Files,
  GitCommit,
  Package,
  Settings,
  Wrench,
} from "lucide-react"
import { getRepository } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@hasir/ui/components/card"
import { usePathname, useRouter } from "next/navigation"
import { Code, ConnectError } from "@connectrpc/connect"
import { Skeleton } from "@hasir/ui/components/skeleton"
import { useQuery } from "@connectrpc/connect-query"
import { Button } from "@hasir/ui/components/button"
import { useEffect, useMemo } from "react"
import { toast } from "sonner"

import { useRepositoryBasePath, useRepositoryId } from "@/lib/resource-address"
import { type OrganizationRepository } from "@/components/repository-item"
import { reverseVisibilityMapper } from "@/lib/visibility-mapper"
import { repositoryTabFromPath } from "@/lib/repository-tabs"
import { RepositoryContext } from "@/lib/repository-context"
import { CloneUrls } from "@/components/clone-urls"
import { customRetry } from "@/lib/query-retry"

export function RepositoryShell({ children }: { children: React.ReactNode }) {
  const router = useRouter()
  const pathname = usePathname()
  const repositoryId = useRepositoryId()
  const basePath = useRepositoryBasePath()

  const {
    data: repositoryData,
    isLoading,
    error,
    refetch,
  } = useQuery(getRepository, { id: repositoryId }, { retry: customRetry })

  const repository = useMemo((): OrganizationRepository | undefined => {
    if (!repositoryData) return undefined

    return {
      id: repositoryData.id,
      name: repositoryData.name,
      visibility:
        reverseVisibilityMapper.get(repositoryData.visibility) || "private",
      organizationSlug: repositoryData.organizationSlug,
      slug: repositoryData.slug,
    }
  }, [repositoryData])

  const activeTab = useMemo(
    () => repositoryTabFromPath(pathname, basePath),
    [pathname, basePath]
  )

  useEffect(() => {
    if (error) {
      if (error instanceof ConnectError) {
        if (error.code === Code.NotFound) {
          toast.error("Repository not found")
          router.push("/dashboard")
          return
        }
        if (error.code === Code.PermissionDenied) {
          toast.error("You don't have permission to view this repository")
          router.push("/dashboard")
          return
        }
      }
      toast.error("Failed to load repository")
    }
  }, [error, router])

  useEffect(() => {
    if (!isLoading && !repository && !pathname.endsWith(repositoryId)) {
      toast.error("Repository not found")
      router.push("/dashboard")
    }
  }, [isLoading, repository, router, pathname, repositoryId])

  const tabs = [
    {
      id: "documentation" as const,
      label: "Documentation",
      icon: Book,
      href: `${basePath}/documentation`,
    },
    {
      id: "files" as const,
      label: "Files",
      icon: Files,
      href: `${basePath}/files`,
    },
    {
      id: "commits" as const,
      label: "Commits",
      icon: GitCommit,
      href: `${basePath}/commits`,
    },
    {
      id: "sdk-preferences" as const,
      label: "SDK Generation",
      icon: Wrench,
      href: `${basePath}/sdk-preferences`,
    },
    {
      id: "cached-packages" as const,
      label: "Cached Packages",
      icon: Package,
      href: `${basePath}/cached-packages`,
    },
    {
      id: "settings" as const,
      label: "Settings",
      icon: Settings,
      href: `${basePath}/settings`,
    },
  ]

  const handleBack = () => {
    router.push("/dashboard")
  }

  const handleNavigate = (href: string) => {
    router.push(href)
  }

  if (isLoading) {
    return (
      <div className="h-[calc(100vh-4.5rem)] overflow-hidden bg-background px-6 py-6">
        <div className="mx-auto flex h-full w-full max-w-6xl gap-6">
          <Card className="h-full w-64 gap-0 overflow-hidden border border-border py-0">
            <CardHeader className="flex shrink-0 items-center border-b border-border bg-transparent px-6 py-4">
              <Skeleton className="h-5 w-20 bg-muted-foreground/20" />
            </CardHeader>
            <CardContent className="space-y-2 py-4">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </CardContent>
          </Card>
          <div className="flex-1 space-y-6 overflow-y-auto">
            <div className="flex items-center gap-4">
              <Skeleton className="size-10 shrink-0" />
              <div>
                <Skeleton className="h-8 w-48" />
                <Skeleton className="mt-1 h-4 w-64" />
              </div>
            </div>
            <Skeleton className="h-64 w-full" />
          </div>
        </div>
      </div>
    )
  }

  if (!repository && !pathname.endsWith(repositoryId)) {
    return null
  }

  return (
    <div className="h-[calc(100vh-4.5rem)] overflow-hidden bg-background px-6 py-6">
      <div className="mx-auto flex h-full w-full max-w-6xl gap-6">
        <Card className="h-full w-64 gap-0 overflow-hidden border border-border py-0">
          <CardHeader className="flex shrink-0 items-center border-b border-border bg-transparent px-6 py-4">
            <CardTitle className="font-mono text-sm font-medium tracking-[0.06em] text-foreground uppercase">
              {repository?.name || "Loading..."}
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 py-4">
            <nav className="space-y-1">
              {tabs.map((tab) => {
                const Icon = tab.icon
                const isActive = activeTab === tab.id

                return (
                  <button
                    key={tab.id}
                    aria-current={isActive ? "page" : undefined}
                    onClick={() => handleNavigate(tab.href)}
                    className={`flex w-full items-center gap-3 rounded-none px-3 py-2.5 font-mono text-sm font-medium tracking-[0.06em] uppercase transition-colors ${
                      isActive
                        ? "bg-primary text-primary-foreground"
                        : "text-muted-foreground hover:bg-primary hover:text-primary-foreground"
                    }`}
                  >
                    <Icon className="size-4" />
                    <span>{tab.label}</span>
                  </button>
                )
              })}
            </nav>
          </CardContent>
        </Card>

        <main className="flex-1 space-y-6 overflow-y-auto">
          <div className="flex items-center gap-4">
            <Button
              variant="ghost"
              size="icon"
              onClick={handleBack}
              className="shrink-0"
            >
              <ArrowLeft className="size-4" />
            </Button>
            <div>
              <h1 className="text-2xl font-semibold">
                {repository?.name || "Loading..."}
              </h1>
              <p className="mt-1 text-sm text-muted-foreground">
                Repository details and configuration
              </p>
            </div>
            <div className="ml-auto">
              {repository && (
                <CloneUrls
                  repositoryId={repository.id}
                  organizationSlug={repositoryData?.organizationSlug}
                  slug={repositoryData?.slug}
                />
              )}
            </div>
          </div>

          <RepositoryContext.Provider
            value={{ repository: repositoryData, isLoading, error, refetch }}
          >
            <div>{children}</div>
          </RepositoryContext.Provider>
        </main>
      </div>
    </div>
  )
}
