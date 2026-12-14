import { notFound } from "next/navigation"

import { resolveRepositoryAddress } from "@/lib/resolve-address"
import { ResourceAddressProvider } from "@/lib/resource-address"
import { RepositoryShell } from "@/components/repository-shell"

export default async function ReadableRepositoryLayout({
  children,
  params,
}: {
  children: React.ReactNode
  params: Promise<{ organizationSlug: string; repositorySlug: string }>
}) {
  const { organizationSlug, repositorySlug } = await params
  const resolved = await resolveRepositoryAddress(
    organizationSlug,
    repositorySlug
  )
  if (!resolved?.repositoryId) {
    notFound()
  }

  const address = `${organizationSlug}/${repositorySlug}`

  return (
    <ResourceAddressProvider
      value={{
        organizationId: resolved.organizationId,
        repositoryId: resolved.repositoryId,
        repositoryAddress: address,
        repositoryBasePath: `/repositories/${address}`,
      }}
    >
      <RepositoryShell>{children}</RepositoryShell>
    </ResourceAddressProvider>
  )
}
