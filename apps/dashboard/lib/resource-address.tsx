"use client"

import { useParams } from "next/navigation"
import { createContext, useContext } from "react"

export interface ResourceAddress {
  organizationId?: string
  repositoryId?: string
  organizationAddress?: string
  repositoryAddress?: string
  repositoryBasePath?: string
}

const ResourceAddressContext = createContext<ResourceAddress | null>(null)

export function ResourceAddressProvider({
  value,
  children,
}: {
  value: ResourceAddress
  children: React.ReactNode
}) {
  return (
    <ResourceAddressContext.Provider value={value}>
      {children}
    </ResourceAddressContext.Provider>
  )
}

function useContextAndParams() {
  const context = useContext(ResourceAddressContext)
  const params = useParams() as Record<string, string | undefined>
  return { context, params }
}

export function useOrganizationId(): string {
  const { context, params } = useContextAndParams()
  const id = context?.organizationId ?? params.id
  if (!id) {
    throw new Error("Organization address is unavailable")
  }
  return id
}

export function useOrganizationAddress(): string {
  const { context, params } = useContextAndParams()
  return context?.organizationAddress ?? params.id ?? ""
}

export function useRepositoryId(): string {
  const { context, params } = useContextAndParams()
  const id = context?.repositoryId ?? params.repositoryId
  if (!id) {
    throw new Error("Repository address is unavailable")
  }
  return id
}

export function useRepositoryBasePath(): string {
  const { context, params } = useContextAndParams()
  if (context?.repositoryBasePath) {
    return context.repositoryBasePath
  }
  const id = context?.repositoryId ?? params.repositoryId
  if (!id) {
    throw new Error("Repository address is unavailable")
  }
  return `/repository/${id}`
}
