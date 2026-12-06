export function organizationPath(id: string, slug?: string): string {
  return `/organization/${slug ?? id}`
}

export function repositoryPath(
  id: string,
  organizationSlug?: string,
  slug?: string
): string {
  if (organizationSlug && slug) {
    return `/repositories/${organizationSlug}/${slug}`
  }
  return `/repository/${id}`
}
