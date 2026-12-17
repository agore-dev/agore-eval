import { Check, Copy } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { Button } from "@/components/ui/button"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // fall through to legacy textarea copy (file:// contexts)
  }
  try {
    const ta = document.createElement("textarea")
    ta.value = text
    ta.style.position = "fixed"
    ta.style.opacity = "0"
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand("copy")
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

export function CopyButton({
  text,
  label = "Copy",
  className,
  size = "icon-xs",
}: {
  text: string
  label?: string
  className?: string
  size?: "icon-xs" | "icon-sm" | "sm"
}) {
  const [copied, setCopied] = useState(false)
  const timer = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(timer.current), [])

  const onCopy = async () => {
    const ok = await copyText(text)
    if (!ok) return
    setCopied(true)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setCopied(false), 1500)
  }

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size={size}
            onClick={onCopy}
            aria-label={copied ? "Copied" : label}
            className={cn("text-muted-foreground hover:text-foreground", className)}
          />
        }
      >
        {copied ? <Check className="size-3.5 text-status-passed" /> : <Copy className="size-3.5" />}
        {size === "sm" && <span>{copied ? "Copied" : label}</span>}
      </TooltipTrigger>
      <TooltipContent>{copied ? "Copied to clipboard" : label}</TooltipContent>
    </Tooltip>
  )
}
