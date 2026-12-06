"use client"

import RepositoryCommitsContent from "@/components/repository-commits-content"
import { useRepositoryId } from "@/lib/resource-address"

export default function CommitsPage() {
  const repositoryId = useRepositoryId()
  return <RepositoryCommitsContent repositoryId={repositoryId} />
}
