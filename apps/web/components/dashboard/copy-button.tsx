"use client";

import { Check, Copy } from "lucide-react";
import { useEffect, useState } from "react";

export function CopyButton({
  disabled = false,
  text,
  label,
  className = "btn btn-secondary h-10",
}: {
  disabled?: boolean;
  text: string;
  label: string;
  className?: string;
}) {
  const [lastText, setLastText] = useState<string>();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");

  useEffect(() => {
    if (state === "idle") return;
    const timer = setTimeout(() => setState("idle"), 2000);
    return () => clearTimeout(timer);
  }, [state]);

  const copy = async () => {
    setLastText(text);
    try {
      await navigator.clipboard.writeText(text);
      setState("copied");
    } catch {
      // The clipboard API needs HTTPS or localhost.
      const area = document.createElement("textarea");
      area.value = text;
      area.style.position = "fixed";
      area.style.opacity = "0";
      try {
        document.body.append(area);
        area.select();
        setState(document.execCommand("copy") ? "copied" : "failed");
      } catch {
        setState("failed");
      } finally {
        area.remove();
      }
    }
  };

  const feedback = lastText === text ? state : "idle";
  return (
    <button
      disabled={disabled}
      type="button"
      onClick={copy}
      className={className}
    >
      {feedback === "copied" ? (
        <Check className="size-4" />
      ) : (
        <Copy className="size-4" />
      )}
      <span aria-live="polite">
        {feedback === "copied"
          ? "Copied"
          : feedback === "failed"
            ? "Could not copy"
            : label}
      </span>
    </button>
  );
}
