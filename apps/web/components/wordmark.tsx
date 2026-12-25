import { site } from "@/lib/site";

export function Mark({ className }: { className?: string }) {
  const paper = 'var(--brand)';
  const ink = 'var(--brand-foreground)';

  return (
    <svg viewBox="0 0 24 24" fill="none" aria-hidden className={className}>
      <rect x="2" y="2" width="20" height="20" rx="2" fill={paper} />
      <path
        d="M6 7h12M6 12h5M6 17h5"
        stroke={ink}
        strokeOpacity=".6"
        strokeWidth="2"
      />
      <rect
        x="13"
        y="10.5"
        width="5.5"
        height="8"
        rx="1"
        fill={ink}
      />
    </svg>
  );
}

export function Wordmark() {
  return (
    <span className="inline-flex items-center gap-2 text-[0.9375rem] leading-none font-semibold tracking-[-0.02em]">
      <Mark className="size-5 shrink-0" />
      {site.name}
    </span>
  );
}
