import type { ReactNode } from "react";

import type { JobStatus } from "@/lib/sample-data";

export function PageHeader({
  title,
  description,
  action,
}: {
  title: string;
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="product-banner mb-8 flex flex-wrap items-end justify-between gap-4">
      <div className="max-w-2xl">
        <h1 className="text-3xl font-semibold tracking-[-0.03em] break-words">
          {title}
        </h1>
        {description ? (
          <p className="mt-2 text-pretty text-muted-foreground">
            {description}
          </p>
        ) : null}
      </div>
      {action}
    </div>
  );
}

/** Shown on every page whose numbers do not come from a running API. */
export function SampleNotice() {
  return (
    <p className="mb-6 rounded-lg bg-warning-soft px-4 py-3 text-[0.9375rem] text-warning">
      Sample data. This page is not connected to your API yet.
    </p>
  );
}

const STATUS: Record<JobStatus, { label: string; className: string }> = {
  completed: { label: "Completed", className: "text-success" },
  processing: { label: "Processing", className: "text-warning" },
  pending: { label: "Waiting", className: "text-muted-foreground" },
  failed: { label: "Failed", className: "text-destructive" },
};

export function Status({ status }: { status: JobStatus }) {
  const { label, className } = STATUS[status];
  return (
    <span
      className={`inline-flex items-center gap-2 font-medium whitespace-nowrap ${className}`}
    >
      <span className="size-2 rounded-full bg-current" />
      {label}
    </span>
  );
}

export function Progress({
  value,
  label,
  failed = false,
}: {
  value: number;
  label: string;
  failed?: boolean;
}) {
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuenow={value}
      aria-valuemin={0}
      aria-valuemax={100}
      className="h-2 overflow-hidden rounded-full bg-surface-3"
    >
      <div
        className={`h-full rounded-full ${failed ? "bg-destructive" : "bg-brand"}`}
        style={{ width: `${value}%` }}
      />
    </div>
  );
}
