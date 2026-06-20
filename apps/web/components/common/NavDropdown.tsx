"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { ChevronDown } from "lucide-react";

type NavItem = { href: string; label: string };

export function NavDropdown({
  label,
  items,
  icon,
}: {
  readonly label: string;
  readonly items: NavItem[];
  readonly icon?: React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node))
        setOpen(false);
    }
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, []);

  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        className="inline-flex items-center gap-1 text-neutral-300 hover:text-white"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {icon ? <span className="text-neutral-400">{icon}</span> : null}
        {label}
        <ChevronDown
          className={`w-4 h-4 transition-transform ${open ? "rotate-180" : ""}`}
        />
      </button>
      {open && (
        <div className="absolute right-0 mt-2 min-w-44 rounded-md border border-neutral-800 bg-neutral-950 shadow-xl z-50">
          <ul className="py-1 text-sm">
            {items.map((item) => (
              <li key={item.href}>
                <Link
                  href={item.href}
                  className="block px-3 py-2 text-neutral-300 hover:text-white hover:bg-neutral-900"
                  onClick={() => setOpen(false)}
                >
                  {item.label}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
