"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export default function BillingPage() {
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            BILLING
          </span>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              Usage
            </CardTitle>
          </CardHeader>
          <CardContent className="text-sm text-neutral-300">
            Current month: $128.44 • Tokens: 3.2M
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
