"use client"

import type { Organization } from "@hasir/proto/gen/js/organization/v1/organization_pb"
import type { Repository } from "@hasir/proto/gen/js/registry/v1/registry_pb"

import { Building2, Package, Search as SearchIcon } from "lucide-react"
import { Skeleton } from "@hasir/ui/components/skeleton"
import { forwardRef } from "react"
import Link from "next/link"

import { organizationPath, repositoryPath } from "@/lib/resource-paths"

interface SearchDropdownProps {
  query: string
  organizations: Organization[]
  repositories: Repository[]
  isLoading: boolean
  error: Error | null
  onResultClick: () => void
}

export const SearchDropdown = forwardRef<HTMLDivElement, SearchDropdownProps>(
  function SearchDropdown(
    { query, organizations, repositories, isLoading, error, onResultClick },
    ref
  ) {
    const hasResults = organizations.length > 0 || repositories.length > 0
    if (!query && !hasResults) {
      return null
    }

    return (
      <div
        ref={ref}
        className="absolute top-full right-0 left-0 z-50 mt-2 max-h-[80vh] overflow-y-auto rounded-md border bg-card"
      >
        <div className="p-4">
          {isLoading && (
            <div className="space-y-3">
              <Skeleton className="h-16 w-full" />
              <Skeleton className="h-16 w-full" />
              <Skeleton className="h-16 w-full" />
            </div>
          )}

          {error && (
            <div className="py-4 text-center text-sm text-destructive">
              Error loading search results: {error.message}
            </div>
          )}

          {!isLoading && !error && !hasResults && query && (
            <div className="py-8 text-center">
              <SearchIcon className="mx-auto mb-3 h-8 w-8 text-muted-foreground" />
              <p className="text-sm text-muted-foreground">
                No results found for &quot;{query}&quot;
              </p>
            </div>
          )}

          {!isLoading && !error && hasResults && (
            <div className="space-y-4">
              {organizations.length > 0 && (
                <div>
                  <h3 className="mb-2 text-xs font-medium text-muted-foreground uppercase">
                    Organizations ({organizations.length})
                  </h3>
                  <div className="space-y-1">
                    {organizations.map((org) => (
                      <Link
                        key={org.id}
                        href={`${organizationPath(org.id, org.slug)}/users`}
                        onClick={onResultClick}
                        className="block rounded-lg p-3 transition-colors hover:bg-accent"
                      >
                        <div className="flex items-center gap-3">
                          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary/10 text-primary">
                            <Building2 className="h-4 w-4" />
                          </div>
                          <div className="min-w-0 flex-1">
                            <div className="text-sm font-medium">
                              {org.name}
                            </div>
                            <div className="text-xs text-muted-foreground">
                              {org.visibility === 0 ? "Public" : "Private"}{" "}
                              organization
                            </div>
                          </div>
                        </div>
                      </Link>
                    ))}
                  </div>
                </div>
              )}

              {repositories.length > 0 && (
                <div>
                  <h3 className="mb-2 text-xs font-medium text-muted-foreground uppercase">
                    Repositories ({repositories.length})
                  </h3>
                  <div className="space-y-1">
                    {repositories.map((repo) => (
                      <Link
                        key={repo.id}
                        href={repositoryPath(
                          repo.id,
                          repo.organizationSlug,
                          repo.slug
                        )}
                        onClick={onResultClick}
                        className="block rounded-lg p-3 transition-colors hover:bg-accent"
                      >
                        <div className="flex items-center gap-3">
                          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                            <Package className="h-4 w-4" />
                          </div>
                          <div className="min-w-0 flex-1">
                            <div className="text-sm font-medium">
                              {repo.name}
                            </div>
                            <div className="text-xs text-muted-foreground">
                              {repo.visibility === 0 ? "Public" : "Private"}{" "}
                              repository
                            </div>
                          </div>
                        </div>
                      </Link>
                    ))}
                  </div>
                </div>
              )}

              {(organizations.length > 0 || repositories.length > 0) && (
                <div className="border-t pt-3">
                  <Link
                    href={`/search?q=${encodeURIComponent(query)}`}
                    onClick={onResultClick}
                    className="block text-center text-sm text-primary hover:underline"
                  >
                    View all results
                  </Link>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    )
  }
)
