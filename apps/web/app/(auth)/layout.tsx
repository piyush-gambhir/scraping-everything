import Link from "next/link";
import type { ReactNode } from "react";

import { AuthProvider } from "@/components/auth/AuthContext";
import { Wordmark } from "@/components/wordmark";

export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      <header className="site-container flex h-16 items-center">
        <Link href="/" className="focus-ring rounded-md">
          <Wordmark />
        </Link>
      </header>
      <main className="auth-card">{children}</main>
    </AuthProvider>
  );
}
