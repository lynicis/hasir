import { redirect } from "next/navigation"

export default async function ReadableRepositoryPage({
  params,
}: {
  params: Promise<{ organizationSlug: string; repositorySlug: string }>
}) {
  const { organizationSlug, repositorySlug } = await params
  redirect(`/repositories/${organizationSlug}/${repositorySlug}/documentation`)
}
