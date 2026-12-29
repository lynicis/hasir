"use client"

import { Check, Copy } from "lucide-react"
import { useState } from "react"

export function CopyCommand({
  command,
  label,
}: {
  command: string
  label: string
}) {
  const [feedback, setFeedback] = useState("")

  async function copy() {
    try {
      await navigator.clipboard.writeText(command)
      setFeedback("Copied")
    } catch {
      setFeedback("Select and copy manually")
    }
  }

  return (
    <div className="command">
      <pre>
        <code>{command}</code>
      </pre>
      <button type="button" aria-label={`Copy ${label}`} onClick={copy}>
        {feedback === "Copied" ? <Check /> : <Copy />}
      </button>
      <span role="status">{feedback}</span>
    </div>
  )
}
