"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export default function ProvidersPage() {
  const providers = [
    "OpenAI",
    "Anthropic",
    "Gemini",
    "Azure OpenAI",
    "NVIDIA NIM",
    "Together AI",
  ];
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            LLM PROVIDERS
          </span>
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {providers.map((p) => (
            <Card key={p} className="bg-neutral-900 border-neutral-700">
              <CardHeader className="pb-2">
                <CardTitle className="text-sm text-white tracking-wider">
                  {p}
                </CardTitle>
              </CardHeader>
              <CardContent className="text-xs text-neutral-400">
                Configure credentials and preferences
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </main>
  );
}
