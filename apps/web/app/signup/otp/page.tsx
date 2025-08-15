"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import Link from "next/link";

export default function SignUpOtpPage() {
  return (
    <main className="min-h-[calc(100vh-56px-56px)] flex items-center">
      <div className="mx-auto max-w-md w-full px-6">
        <div className="mb-6 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            SIGN UP • OTP
          </span>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              ONE-TIME PASSCODE
            </CardTitle>
          </CardHeader>
          <CardContent>
            <form className="space-y-4">
              <div>
                <label htmlFor="email" className="text-xs text-neutral-400">
                  Email
                </label>
                <Input
                  id="email"
                  name="email"
                  type="email"
                  placeholder="you@example.com"
                  className="mt-1 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                />
              </div>
              <div>
                <label htmlFor="otp" className="text-xs text-neutral-400">
                  OTP
                </label>
                <Input
                  id="otp"
                  name="otp"
                  placeholder="123456"
                  className="mt-1 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                />
              </div>
              <Button className="w-full bg-orange-500 hover:bg-orange-600 text-white">
                Verify & Create Account
              </Button>
            </form>
            <div className="mt-4 text-xs text-neutral-400">
              Prefer magic link or password?{" "}
              <Link
                className="text-neutral-300 hover:text-white"
                href="/signup/magic"
              >
                Magic Link
              </Link>{" "}
              •{" "}
              <Link
                className="text-neutral-300 hover:text-white"
                href="/signup"
              >
                Password sign up
              </Link>
            </div>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
