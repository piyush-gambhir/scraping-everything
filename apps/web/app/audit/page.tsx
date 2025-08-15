"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export default function AuditPage() {
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            AUDIT LOG
          </span>
        </div>
        <div className="grid gap-4">
          {[
            "Job job_01 created",
            "Webhook sent",
            "Provider failover to Anthropic",
          ].map((e, i) => (
            <Card
              key={`${e}-${i}`}
              className="bg-neutral-900 border-neutral-700"
            >
              <CardHeader className="pb-2">
                <CardTitle className="text-sm text-white tracking-wider">
                  {e}
                </CardTitle>
              </CardHeader>
              <CardContent className="text-xs text-neutral-400">
                2025-06-25T10:21:00Z
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </main>
  );
}
