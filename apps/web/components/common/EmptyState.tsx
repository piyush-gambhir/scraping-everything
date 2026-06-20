"use client";

import type React from "react";

export function EmptyState({
  title,
  subtitle,
  icon,
  action,
}: Readonly<{
  title: string;
  subtitle?: string;
  icon?: React.ReactNode;
  action?: React.ReactNode;
}>) {
  return (
    <div className="w-full border border-neutral-800 rounded-md bg-neutral-900 p-8 text-center">
      <div className="mx-auto mb-3 flex h-10 w-10 items-center justify-center rounded-full border border-neutral-800 bg-neutral-950">
        {icon}
      </div>
      <div className="text-sm font-medium text-white">{title}</div>
      {subtitle ? (
        <div className="mt-1 text-xs text-neutral-400">{subtitle}</div>
      ) : null}
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  );
}
