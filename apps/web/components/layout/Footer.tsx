import Link from "next/link";

export function Footer() {
  return (
    <footer className="border-t border-neutral-800">
      <div className="mx-auto max-w-6xl px-6 py-8 text-xs text-neutral-500 flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full" />
          <span>System stable • v0.1</span>
        </div>
        <nav className="flex items-center gap-4">
          <Link className="hover:text-white" href="/status">
            Status
          </Link>
          <Link className="hover:text-white" href="/docs">
            Docs
          </Link>
          <Link className="hover:text-white" href="/settings">
            Settings
          </Link>
        </nav>
      </div>
    </footer>
  );
}
