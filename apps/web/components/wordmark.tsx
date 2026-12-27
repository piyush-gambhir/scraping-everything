import { Globe } from "lucide-react";

export function Mark({ className }: { className?: string }) {
  return <Globe className={className} aria-hidden="true" strokeWidth={1.8} />;
}

export function Wordmark() {
  return (
    <span className="product-mark">
      <Mark />
      Scraping Everything
    </span>
  );
}
