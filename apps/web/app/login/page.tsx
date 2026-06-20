"use client";

import { useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/components/auth/AuthContext";
import { Shield } from "lucide-react";
import { useRouter } from "next/navigation";
import Link from "next/link";

export default function LoginPage() {
  const { login } = useAuth();
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setIsSubmitting(true);
    setTimeout(() => {
      login(email.trim());
      router.push("/scraping");
    }, 400);
  }

  return (
    <main className="min-h-[calc(100vh-56px-56px)] flex items-center">
      <div className="mx-auto max-w-md w-full px-6">
        <div className="mb-6 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            SECURE ACCESS
          </span>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              LOGIN
            </CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleSubmit} className="space-y-4">
              <div>
                <label htmlFor="email" className="text-xs text-neutral-400">
                  Email
                </label>
                <Input
                  id="email"
                  name="email"
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@example.com"
                  className="mt-1 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                  required
                />
              </div>
              <div>
                <label htmlFor="password" className="text-xs text-neutral-400">
                  Password
                </label>
                <Input
                  id="password"
                  name="password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  className="mt-1 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                />
              </div>
              <Button
                type="submit"
                disabled={isSubmitting}
                className="w-full bg-orange-500 hover:bg-orange-600 text-white"
              >
                <Shield className="w-4 h-4 mr-2" />
                {isSubmitting ? "Signing in…" : "Sign in"}
              </Button>
            </form>
            <div className="mt-4 text-xs text-neutral-400">
              Prefer Magic Link or OTP?{" "}
              <Link
                className="text-neutral-300 hover:text-white"
                href="/login/magic"
              >
                Magic Link
              </Link>{" "}
              •{" "}
              <Link
                className="text-neutral-300 hover:text-white"
                href="/login/otp"
              >
                OTP
              </Link>
            </div>
            <div className="mt-2 text-xs text-neutral-400">
              Forgot password?{" "}
              <Link
                className="text-neutral-300 hover:text-white"
                href="/forgot-password"
              >
                Reset
              </Link>
            </div>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
