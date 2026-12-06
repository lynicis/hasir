"use client"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@hasir/ui/components/dropdown-menu"
import { Check, Copy, HelpCircle } from "lucide-react"
import { Button } from "@hasir/ui/components/button"
import { Input } from "@hasir/ui/components/input"
import { useState } from "react"
import { toast } from "sonner"
import Link from "next/link"

interface CloneUrlsProps {
  repositoryId: string
  organizationSlug?: string
  slug?: string
}

export function CloneUrls({
  repositoryId,
  organizationSlug,
  slug,
}: CloneUrlsProps) {
  const [protocol, setProtocol] = useState<"HTTPS" | "SSH">("HTTPS")
  const [copied, setCopied] = useState(false)

  const apiUrl = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"

  const urlObj = new URL(apiUrl)
  const host = urlObj.hostname
  const port = urlObj.port ? `:${urlObj.port}` : ""

  const repositoryAddress =
    organizationSlug && slug ? `${organizationSlug}/${slug}` : repositoryId
  const url =
    protocol === "HTTPS"
      ? `${apiUrl}/git/${repositoryAddress}.git`
      : `ssh://git@${host}${port}/${repositoryAddress}.git`

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
      toast.success("Copied to clipboard")
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error("Failed to copy URL")
    }
  }

  return (
    <div className="flex w-full max-w-lg flex-col gap-1">
      <div className="flex items-center gap-2">
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button variant="outline" className="w-[80px]" />}
          >
            {protocol}
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem onClick={() => setProtocol("HTTPS")}>
              HTTPS
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setProtocol("SSH")}>
              SSH
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <div className="relative flex-1">
          <Input
            readOnly
            value={url}
            className="pr-20 font-mono text-sm"
            onClick={(e) => e.currentTarget.select()}
          />
          <Button
            size="icon"
            variant="ghost"
            className="absolute top-0 right-0 h-full w-10 text-muted-foreground hover:text-foreground"
            onClick={handleCopy}
            aria-label="Copy to clipboard"
          >
            {copied ? (
              <Check className="size-4" />
            ) : (
              <Copy className="size-4" />
            )}
          </Button>
        </div>
      </div>
      {protocol === "SSH" && (
        <Link
          href="/docs/ssh-configuration"
          className="flex items-center gap-1 self-end text-xs text-muted-foreground transition-colors hover:text-primary"
        >
          <HelpCircle className="size-3" />
          <span>How to configure SSH?</span>
        </Link>
      )}
    </div>
  )
}
