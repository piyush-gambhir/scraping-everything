"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export default function DocsPage() {
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">DOCS</span>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              API
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-4 text-sm text-neutral-300">
            <p>
              Use your API Key to authenticate with the platform. Endpoints will
              be shared separately.
            </p>
            <div className="rounded-md border border-neutral-800 bg-neutral-950 p-4">
              <pre className="whitespace-pre-wrap break-words text-xs">
                curl -H &quot;Authorization: Bearer &lt;API_KEY&gt;&quot;
                https://api.your-domain.com/health
              </pre>
            </div>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
