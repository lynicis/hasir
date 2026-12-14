"use client"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@hasir/ui/components/alert-dialog"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@hasir/ui/components/dialog"
import {
  type CachedPackage,
  CachedPackageSource,
  CachedPackageStatus,
  RegistryService,
  type Repository,
} from "@hasir/proto/gen/js/registry/v1/registry_pb"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@hasir/ui/components/card"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@hasir/ui/components/table"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@hasir/ui/components/empty"
import { getRepositoryCachedPackages } from "@hasir/proto/gen/js/registry/v1/registry-RegistryService_connectquery"
import { getMembers } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@hasir/ui/components/collapsible"
import { Alert, AlertDescription, AlertTitle } from "@hasir/ui/components/alert"
import { Field, FieldGroup, FieldLabel } from "@hasir/ui/components/field"
import { ChevronDown, Package, Plus, RefreshCw } from "lucide-react"
import { Role } from "@hasir/proto/gen/js/shared/role_pb"
import { Spinner } from "@hasir/ui/components/spinner"
import { timestampDate } from "@bufbuild/protobuf/wkt"
import { Button } from "@hasir/ui/components/button"
import { useQuery } from "@connectrpc/connect-query"
import { Badge } from "@hasir/ui/components/badge"
import { Input } from "@hasir/ui/components/input"
import { ConnectError } from "@connectrpc/connect"
import { useContext, useState } from "react"
import { toast } from "sonner"
import Link from "next/link"

import { useRepositoryBasePath } from "@/lib/resource-address"
import { RepositoryContext } from "@/lib/repository-context"
import { useSession } from "@/lib/session-provider"
import { customRetry } from "@/lib/query-retry"
import { useClient } from "@/lib/use-client"

const sources = {
  [CachedPackageSource.UNSPECIFIED]: "Unknown",
  [CachedPackageSource.AUTO]: "Auto",
  [CachedPackageSource.MANUAL]: "Manual",
  [CachedPackageSource.SEEDED]: "Seeded",
}
const statuses = {
  [CachedPackageStatus.UNSPECIFIED]: "Unknown",
  [CachedPackageStatus.CACHED]: "Cached",
  [CachedPackageStatus.SYNCING]: "Syncing",
  [CachedPackageStatus.FAILED]: "Failed",
}

export default function RepositoryCachedPackagesContent() {
  const context = useContext(RepositoryContext)
  const basePath = useRepositoryBasePath()
  if (context?.isLoading) return <Spinner />
  const repository = context?.repository
  if (!repository)
    return <Alert variant="destructive">Could not load repository.</Alert>
  if (!repository.managedByBuf) {
    return (
      <Alert>
        <Package />
        <AlertTitle>Buf management required</AlertTitle>
        <AlertDescription>
          Remote package caching is available only for Buf-managed repositories.
          <Link href={`${basePath}/settings`}>Repository Settings</Link>
        </AlertDescription>
      </Alert>
    )
  }
  return <ManagedPackages key={repository.id} repository={repository} />
}

function ManagedPackages({ repository }: { repository: Repository }) {
  const { session } = useSession()
  const client = useClient(RegistryService)
  const repositoryId = repository.id
  const { data: members } = useQuery(
    getMembers,
    { id: repository.organizationId },
    { retry: customRetry }
  )
  const isOwner =
    !!session?.user?.email &&
    !!members?.members.some(
      (member) =>
        member.email === session.user?.email && member.role === Role.OWNER
    )
  const { data, isLoading, error, refetch } = useQuery(
    getRepositoryCachedPackages,
    { repositoryId },
    { retry: customRetry }
  )
  const [pending, setPending] = useState<string | null>(null)

  async function mutate(
    action: string,
    request: () => Promise<unknown>,
    message: string
  ) {
    setPending(action)
    try {
      await request()
      toast.success(message)
      await refetch()
      return true
    } catch (err) {
      toast.error(
        err instanceof ConnectError
          ? err.rawMessage
          : "Could not update cached packages."
      )
      return false
    } finally {
      setPending(null)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Cached Remote Packages</CardTitle>
        <CardDescription>
          Cache Buf Schema Registry modules to generate SDKs and documentation
          offline.
        </CardDescription>
        {isOwner && (
          <CardAction>
            <AddCachedPackageDialog
              busy={pending !== null}
              onAdd={(moduleName, ref) =>
                mutate(
                  "add",
                  () =>
                    client.cacheRepositoryPackage({
                      repositoryId,
                      moduleName,
                      ref,
                    }),
                  "Package cached"
                )
              }
            />
          </CardAction>
        )}
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <Spinner />
        ) : error ? (
          <Alert variant="destructive">
            <AlertTitle>Could not load cached packages</AlertTitle>
            <AlertDescription>
              <Button variant="outline" onClick={() => refetch()}>
                Retry
              </Button>
            </AlertDescription>
          </Alert>
        ) : data?.packages.length ? (
          <CachedPackagesTable
            packages={data.packages}
            isOwner={isOwner}
            pending={pending}
            onRefresh={(packageId) =>
              mutate(
                packageId,
                () =>
                  client.refreshRepositoryCachedPackage({
                    repositoryId,
                    packageId,
                  }),
                "Package refreshed"
              )
            }
            onRemove={(packageId) =>
              mutate(
                "remove",
                () =>
                  client.deleteRepositoryCachedPackage({
                    repositoryId,
                    packageId,
                  }),
                "Package removed"
              )
            }
          />
        ) : (
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Package />
              </EmptyMedia>
              <EmptyTitle>No cached packages</EmptyTitle>
              <EmptyDescription>
                Modules will appear here when this repository uses them during
                generation.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
      </CardContent>
    </Card>
  )
}

function CachedPackagesTable({
  packages,
  isOwner,
  pending,
  onRefresh,
  onRemove,
}: {
  packages: CachedPackage[]
  isOwner: boolean
  pending: string | null
  onRefresh: (id: string) => Promise<boolean>
  onRemove: (id: string) => Promise<boolean>
}) {
  return (
    <Table aria-label="Cached remote packages">
      <TableHeader>
        <TableRow>
          <TableHead>Module</TableHead>
          <TableHead>Commit</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>Source</TableHead>
          <TableHead>Last synced</TableHead>
          {isOwner && <TableHead>Actions</TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {packages.map((pkg) => {
          const synced = pkg.lastSyncedAt && timestampDate(pkg.lastSyncedAt)
          const count = pkg.transitiveDeps.length
          const label = pkg.ref
            ? `${pkg.moduleName}:${pkg.ref}`
            : pkg.moduleName
          return (
            <TableRow key={pkg.id}>
              <TableCell>
                <div className="flex items-center gap-2">
                  <code className="font-mono text-xs">{pkg.moduleName}</code>
                  {pkg.ref && <Badge variant="outline">{pkg.ref}</Badge>}
                </div>
                {count ? (
                  <Collapsible>
                    <CollapsibleTrigger
                      render={<Button size="xs" variant="ghost" />}
                    >
                      {count} {count === 1 ? "dependency" : "dependencies"}
                      <ChevronDown data-icon="inline-end" />
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                      <ul className="flex flex-col gap-1 py-2 font-mono text-xs">
                        {pkg.transitiveDeps.map((dep) => (
                          <li key={dep.name} title={dep.digest}>
                            {dep.name} · {dep.commit.slice(0, 7)}
                          </li>
                        ))}
                      </ul>
                    </CollapsibleContent>
                  </Collapsible>
                ) : (
                  <span className="text-xs text-muted-foreground">
                    0 dependencies
                  </span>
                )}
              </TableCell>
              <TableCell>
                <code className="font-mono text-xs" title={pkg.commit}>
                  {pkg.commit.slice(0, 7) || "—"}
                </code>
              </TableCell>
              <TableCell>
                <Badge
                  variant={
                    pkg.status === CachedPackageStatus.FAILED
                      ? "destructive"
                      : "secondary"
                  }
                >
                  {statuses[pkg.status]}
                </Badge>
                {pkg.errorMessage && (
                  <p className="max-w-xs text-xs whitespace-normal text-destructive">
                    {pkg.errorMessage}
                  </p>
                )}
              </TableCell>
              <TableCell>
                <Badge variant="outline">{sources[pkg.source]}</Badge>
              </TableCell>
              <TableCell>
                {synced ? (
                  <time dateTime={synced.toISOString()}>
                    {synced.toLocaleString()}
                  </time>
                ) : (
                  "Never"
                )}
              </TableCell>
              {isOwner && (
                <TableCell>
                  <div className="flex items-center gap-2">
                    <Button
                      size="icon-sm"
                      variant="outline"
                      aria-label={`Refresh ${label}`}
                      disabled={pending !== null}
                      onClick={() => onRefresh(pkg.id)}
                    >
                      {pending === pkg.id ? <Spinner /> : <RefreshCw />}
                    </Button>
                    <DeleteCachedPackageDialog
                      label={label}
                      busy={pending !== null}
                      onRemove={() => onRemove(pkg.id)}
                    />
                  </div>
                </TableCell>
              )}
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

function AddCachedPackageDialog({
  busy,
  onAdd,
}: {
  busy: boolean
  onAdd: (name: string, ref: string) => Promise<boolean>
}) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
      <DialogTrigger render={<Button disabled={busy} />}>
        <Plus data-icon="inline-start" />
        Cache Package
      </DialogTrigger>
      <DialogContent showCloseButton={!busy}>
        <DialogHeader>
          <DialogTitle>Cache Package</DialogTitle>
          <DialogDescription>
            Enter a BSR module name. Leave the ref blank to use its default
            label.
          </DialogDescription>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={async (event) => {
            event.preventDefault()
            const form = new FormData(event.currentTarget)
            if (
              await onAdd(
                String(form.get("moduleName")).trim(),
                String(form.get("ref")).trim()
              )
            )
              setOpen(false)
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="cache-module">Module name</FieldLabel>
              <Input
                id="cache-module"
                name="moduleName"
                placeholder="buf.build/googleapis/googleapis"
                required
                pattern="buf\.build/[a-z0-9][a-z0-9\-]*/[a-z0-9][a-z0-9\-]*"
                title="Use buf.build/owner/module"
                maxLength={255}
                disabled={busy}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="cache-ref">Ref (optional)</FieldLabel>
              <Input
                id="cache-ref"
                name="ref"
                placeholder="main or v0.10.0"
                pattern="[a-zA-Z0-9][a-zA-Z0-9._\/\-]*"
                title="Use a label, tag, or commit"
                maxLength={255}
                disabled={busy}
              />
            </Field>
          </FieldGroup>
          <DialogFooter>
            <DialogClose
              render={
                <Button type="button" variant="outline" disabled={busy} />
              }
            >
              Cancel
            </DialogClose>
            <Button type="submit" disabled={busy}>
              {busy && <Spinner data-icon="inline-start" />}Cache Package
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function DeleteCachedPackageDialog({
  label,
  busy,
  onRemove,
}: {
  label: string
  busy: boolean
  onRemove: () => Promise<boolean>
}) {
  const [open, setOpen] = useState(false)
  return (
    <AlertDialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
      <AlertDialogTrigger
        render={
          <Button
            variant="destructive"
            size="sm"
            disabled={busy}
            aria-label={`Remove ${label}`}
          />
        }
      >
        Remove
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Remove cached package?</AlertDialogTitle>
          <AlertDialogDescription>
            Remove <strong>{label}</strong> from this repository’s cache? Other
            repositories will keep their copies.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={busy}
            onClick={async () => {
              if (await onRemove()) setOpen(false)
            }}
          >
            {busy && <Spinner data-icon="inline-start" />}Remove Package
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
