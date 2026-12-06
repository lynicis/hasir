"use client"

import { Button } from "@hasir/ui/components/button"
import { Trash2 } from "lucide-react"
import Link from "next/link"

import { repositoryPath } from "@/lib/resource-paths"

export interface OrganizationRepository {
  id: string
  name: string
  visibility: "public" | "private"
  managedByBuf?: boolean
  organizationSlug?: string
  slug?: string
}

interface RepositoryItemProps {
  repository: OrganizationRepository
  onDelete: (repository: OrganizationRepository) => void
}

export function RepositoryItem({ repository, onDelete }: RepositoryItemProps) {
  const detailUrl = repositoryPath(
    repository.id,
    repository.organizationSlug,
    repository.slug
  )

  return (
    <div className="flex items-center justify-between rounded-md border bg-card px-4 py-3 transition-colors hover:bg-accent">
      <Link href={detailUrl} className="flex flex-1 items-center gap-3">
        <div className="flex flex-1 flex-col">
          <div className="flex items-center gap-2">
            <span className="text-sm font-medium hover:underline">
              {repository.name}
            </span>
            <span
              className={`rounded-none px-2 py-0.5 font-mono text-xs uppercase ${
                repository.visibility === "public"
                  ? "bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
                  : "bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300"
              }`}
            >
              {repository.visibility}
            </span>
          </div>
        </div>
      </Link>
      <div className="flex items-center gap-2">
        <Button
          variant="ghost"
          size="icon"
          onClick={(e) => {
            e.preventDefault()
            onDelete(repository)
          }}
        >
          <Trash2 className="size-4" />
        </Button>
      </div>
    </div>
  )
}
