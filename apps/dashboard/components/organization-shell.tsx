"use client"

import { getMembers } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@hasir/ui/components/card"
import { Role } from "@hasir/proto/gen/js/shared/role_pb"
import { Building2, Settings, Users } from "lucide-react"
import { useQuery } from "@connectrpc/connect-query"
import { usePathname } from "next/navigation"
import { useMemo } from "react"
import Link from "next/link"

import type { Permission } from "@/components/member-item"

import {
  useOrganizationAddress,
  useOrganizationId,
} from "@/lib/resource-address"
import { useSession } from "@/lib/session-provider"
import { customRetry } from "@/lib/query-retry"

const tabs = [
  { id: "users", label: "Users", icon: Users, path: "users" as const },
  {
    id: "settings",
    label: "Organization",
    icon: Building2,
    path: "settings" as const,
  },
  {
    id: "repositories",
    label: "Repositories",
    icon: Settings,
    path: "repositories" as const,
  },
] as const

const memberRoleMapper = new Map<Role, Permission>([
  [Role.OWNER, "owner"],
  [Role.AUTHOR, "author"],
  [Role.READER, "reader"],
])

export function OrganizationShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const organizationId = useOrganizationId()
  const organizationAddress = useOrganizationAddress()
  const organizationBasePath = `/organization/${organizationAddress}`
  const { session } = useSession()
  const activeSegment = pathname.split("/").filter(Boolean).at(-1)

  const { data: membersData } = useQuery(
    getMembers,
    { id: organizationId },
    { retry: customRetry }
  )

  const currentMemberPermission = useMemo<Permission | null>(() => {
    if (!membersData?.members || !session?.user?.email) {
      return null
    }

    const currentMember = membersData.members.find(
      (member) => member.email === session.user?.email
    )

    if (!currentMember) {
      return null
    }

    return memberRoleMapper.get(currentMember.role) as Permission
  }, [membersData, session])

  const canSeeOrganizationTab = currentMemberPermission === "owner"

  return (
    <div className="h-[calc(100vh-4.5rem)] overflow-hidden bg-background px-6 py-6">
      <div className="mx-auto flex h-full w-full max-w-6xl gap-6">
        <Card className="h-full w-64 gap-0 overflow-hidden border border-border py-0">
          <CardHeader className="flex shrink-0 items-center border-b border-border bg-transparent px-6 py-4">
            <CardTitle className="font-mono text-sm font-medium tracking-[0.06em] text-foreground uppercase">
              Settings
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 py-4">
            <nav className="space-y-1">
              {tabs.map((tab) => {
                if (tab.id === "settings" && !canSeeOrganizationTab) {
                  return null
                }
                const Icon = tab.icon
                const href = `${organizationBasePath}/${tab.path}`
                const isActive =
                  activeSegment === tab.path ||
                  (tab.path === "users" && pathname === organizationBasePath)
                return (
                  <Link
                    key={tab.id}
                    href={href}
                    className={`flex w-full items-center gap-3 rounded-none px-3 py-2.5 font-mono text-sm font-medium tracking-[0.06em] uppercase transition-colors ${
                      isActive
                        ? "bg-primary text-primary-foreground"
                        : "text-muted-foreground hover:bg-primary hover:text-primary-foreground"
                    }`}
                  >
                    <Icon className="size-4" />
                    <span>{tab.label}</span>
                  </Link>
                )
              })}
            </nav>
          </CardContent>
        </Card>
        <main className="flex-1 overflow-y-auto">{children}</main>
      </div>
    </div>
  )
}
