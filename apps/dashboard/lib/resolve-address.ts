import { getSession, isExpiredMillis } from "@/lib/session"

const UUID_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export interface ResolvedResourceAddress {
  organizationId: string
  repositoryId?: string
}

export function isResourceUuid(value: string): boolean {
  return UUID_PATTERN.test(value)
}

async function resolve(path: string): Promise<ResolvedResourceAddress | null> {
  const baseUrl = (process.env.NEXT_PUBLIC_API_URL ?? "").replace(/\/$/, "")
  const session = await getSession()
  if (
    !baseUrl ||
    !session.user ||
    !session.accessToken ||
    isExpiredMillis(session.expiresAt)
  ) {
    return null
  }

  try {
    const response = await fetch(`${baseUrl}/resource-addresses/${path}`, {
      cache: "no-store",
      headers: { Authorization: `Bearer ${session.accessToken}` },
    })
    if (!response.ok) {
      return null
    }
    const data = (await response.json()) as Partial<ResolvedResourceAddress>
    if (!data.organizationId) {
      return null
    }
    return {
      organizationId: data.organizationId,
      repositoryId: data.repositoryId,
    }
  } catch {
    return null
  }
}

export async function resolveOrganizationAddress(
  value: string
): Promise<ResolvedResourceAddress | null> {
  if (isResourceUuid(value)) {
    return { organizationId: value }
  }
  return resolve(`organizations/${encodeURIComponent(value)}`)
}

export async function resolveRepositoryAddress(
  organizationValue: string,
  repositoryValue: string
): Promise<ResolvedResourceAddress | null> {
  if (isResourceUuid(repositoryValue)) {
    return {
      organizationId: isResourceUuid(organizationValue)
        ? organizationValue
        : "",
      repositoryId: repositoryValue,
    }
  }
  return resolve(
    `repositories/${encodeURIComponent(organizationValue)}/${encodeURIComponent(repositoryValue)}`
  )
}
