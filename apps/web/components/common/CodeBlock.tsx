"use client";

import type React from "react";

export function CodeBlock({
  children,
}: {
  readonly children: React.ReactNode;
}) {
  return (
    <pre className="text-xs text-neutral-300 whitespace-pre-wrap break-words bg-neutral-950 border border-neutral-800 rounded-md p-4">
      {children}
    </pre>
  );
}
