"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";

export default function WebhooksPage() {
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            WEBHOOKS
          </span>
        </div>
        <div className="flex items-center justify-between mb-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">
            Endpoints
          </h1>
          <Button className="bg-orange-500 hover:bg-orange-600 text-white">
            Add Endpoint
          </Button>
        </div>
        <div className="grid gap-4">
          {["/webhooks/scrape", "/webhooks/batch"].map((p) => (
            <Card key={p} className="bg-neutral-900 border-neutral-700">
              <CardHeader className="pb-2">
                <CardTitle className="text-sm text-white tracking-wider">
                  {p}
                </CardTitle>
              </CardHeader>
              <CardContent className="text-xs text-neutral-400">
                POST • Secret: •••••
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </main>
  );
}
