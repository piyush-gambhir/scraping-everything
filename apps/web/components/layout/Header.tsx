"use client";

import { useState } from "react";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/components/auth/AuthContext";
import { Menu, X, Layers, Target, BarChart3 } from "lucide-react";
import { NavDropdown } from "@/components/common/NavDropdown";

export function Header() {
  const { isAuthenticated, logout } = useAuth();
  const [mobileOpen, setMobileOpen] = useState(false);

  const NavLinks = () => (
    <>
      <Link href="/scraping" className="text-neutral-300 hover:text-white">
        Scraping
      </Link>
      <NavDropdown
        label="Design"
        icon={<Layers className="w-4 h-4" />}
        items={[
          { href: "/schemas", label: "Schemas" },
          { href: "/providers", label: "Providers" },
        ]}
      />
      <NavDropdown
        label="Operations"
        icon={<Target className="w-4 h-4" />}
        items={[
          { href: "/jobs", label: "Jobs" },
          { href: "/batches", label: "Batches" },
          { href: "/webhooks", label: "Webhooks" },
        ]}
      />
      <NavDropdown
        label="Insights"
        icon={<BarChart3 className="w-4 h-4" />}
        items={[
          { href: "/status", label: "Status" },
          { href: "/billing", label: "Billing" },
          { href: "/audit", label: "Audit" },
          { href: "/docs", label: "Docs" },
        ]}
      />
      <Link href="/settings" className="text-neutral-300 hover:text-white">
        Settings
      </Link>
    </>
  );

  return (
    <header className="sticky top-0 z-40 border-b border-neutral-800 bg-black/70 backdrop-blur">
      <div className="mx-auto max-w-6xl px-6 h-14 flex items-center justify-between">
        <Link href="/" className="text-sm font-bold tracking-wider text-white">
          TSP
        </Link>
        <nav className="hidden md:flex items-center gap-4 text-sm">
          <NavLinks />
          {isAuthenticated ? (
            <Button
              onClick={logout}
              className="bg-orange-500 hover:bg-orange-600 text-white h-8 px-3"
            >
              Logout
            </Button>
          ) : (
            <div className="flex items-center gap-2">
              <Button
                asChild
                variant="outline"
                className="h-8 px-3 border-neutral-700 text-neutral-300 hover:bg-neutral-800"
              >
                <Link href="/login">Login</Link>
              </Button>
              <Button
                asChild
                className="h-8 px-3 bg-orange-500 hover:bg-orange-600 text-white"
              >
                <Link href="/signup">Sign Up</Link>
              </Button>
            </div>
          )}
        </nav>
        <button
          type="button"
          className="md:hidden text-neutral-300 hover:text-white"
          aria-label="Toggle menu"
          onClick={() => setMobileOpen((v) => !v)}
        >
          {mobileOpen ? (
            <X className="w-5 h-5" />
          ) : (
            <Menu className="w-5 h-5" />
          )}
        </button>
      </div>

      {mobileOpen && (
        <div className="md:hidden border-t border-neutral-800 bg-neutral-950">
          <div className="mx-auto max-w-6xl px-6 py-4 flex flex-col gap-3 text-sm">
            {/* Flattened for mobile */}
            <Link
              href="/scraping"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Scraping
            </Link>
            <Link
              href="/schemas"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Schemas
            </Link>
            <Link
              href="/providers"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Providers
            </Link>
            <Link
              href="/jobs"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Jobs
            </Link>
            <Link
              href="/batches"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Batches
            </Link>
            <Link
              href="/webhooks"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Webhooks
            </Link>
            <Link
              href="/status"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Status
            </Link>
            <Link
              href="/billing"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Billing
            </Link>
            <Link
              href="/audit"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Audit
            </Link>
            <Link
              href="/docs"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Docs
            </Link>
            <Link
              href="/settings"
              onClick={() => setMobileOpen(false)}
              className="text-neutral-300 hover:text-white"
            >
              Settings
            </Link>
            {isAuthenticated ? (
              <Button
                onClick={() => {
                  logout();
                  setMobileOpen(false);
                }}
                className="mt-2 bg-orange-500 hover:bg-orange-600 text-white h-8 px-3"
              >
                Logout
              </Button>
            ) : (
              <div className="flex items-center gap-2 mt-2">
                <Button
                  asChild
                  variant="outline"
                  className="h-8 px-3 border-neutral-700 text-neutral-300 hover:bg-neutral-800"
                >
                  <Link href="/login" onClick={() => setMobileOpen(false)}>
                    Login
                  </Link>
                </Button>
                <Button
                  asChild
                  className="h-8 px-3 bg-orange-500 hover:bg-orange-600 text-white"
                >
                  <Link href="/signup" onClick={() => setMobileOpen(false)}>
                    Sign Up
                  </Link>
                </Button>
              </div>
            )}
          </div>
        </div>
      )}
    </header>
  );
}
