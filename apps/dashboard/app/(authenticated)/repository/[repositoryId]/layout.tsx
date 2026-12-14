import { ResourceAddressProvider } from "@/lib/resource-address"
import { RepositoryShell } from "@/components/repository-shell"

export default async function RepositoryLayout({
  children,
  params,
}: {
  children: React.ReactNode
  params: Promise<{ repositoryId: string }>
}) {
  const { repositoryId } = await params

  return (
    <ResourceAddressProvider
      value={{
        repositoryId,
        repositoryAddress: repositoryId,
        repositoryBasePath: `/repository/${repositoryId}`,
      }}
    >
      <RepositoryShell>{children}</RepositoryShell>
    </ResourceAddressProvider>
  )
}
