const tabs = [
  "documentation",
  "files",
  "commits",
  "sdk-preferences",
  "cached-packages",
  "settings",
] as const

export type RepositoryTab = (typeof tabs)[number]

export function repositoryTabFromPath(
  pathname: string,
  basePath: string
): RepositoryTab {
  const prefix = `${basePath}/`
  if (!pathname.startsWith(prefix)) {
    return "documentation"
  }
  const segment = pathname.slice(prefix.length).split("/")[0]
  return tabs.includes(segment as RepositoryTab)
    ? (segment as RepositoryTab)
    : "documentation"
}
