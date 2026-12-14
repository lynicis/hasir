import type { Metadata } from "next"

import RepositoryCachedPackagesContent from "@/components/repository-cached-packages-content"

export const metadata: Metadata = {
  title: "Cached Packages - Repository | Hasir",
  description: "Manage Buf Schema Registry packages for offline generation",
}

export default function CachedPackagesPage() {
  return <RepositoryCachedPackagesContent />
}
