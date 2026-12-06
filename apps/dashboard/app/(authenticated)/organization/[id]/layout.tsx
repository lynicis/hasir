import { notFound } from "next/navigation"

import { OrganizationShell } from "@/components/organization-shell"
import { resolveOrganizationAddress } from "@/lib/resolve-address"
import { ResourceAddressProvider } from "@/lib/resource-address"

export default async function OrganizationLayout({
  children,
  params,
}: {
  children: React.ReactNode
  params: Promise<{ id: string }>
}) {
  const { id } = await params
  const resolved = await resolveOrganizationAddress(id)
  if (!resolved) {
    notFound()
  }

  return (
    <ResourceAddressProvider
      value={{
        organizationId: resolved.organizationId,
        organizationAddress: id,
      }}
    >
      <OrganizationShell>{children}</OrganizationShell>
    </ResourceAddressProvider>
  )
}
