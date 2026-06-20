import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Brain, Globe, Layers, Server, Zap } from "lucide-react";
import Link from "next/link";

const GRID_CELLS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
  .split("")
  .slice(0, 36);

export default function LandingPage() {
  return (
    <main className="min-h-screen">
      <section className="relative overflow-hidden border-b border-neutral-800">
        <div className="mx-auto max-w-6xl px-6 py-16 md:py-24">
          <div className="grid items-center gap-12 md:grid-cols-2">
            <div className="space-y-6">
              <div className="inline-flex items-center gap-2 rounded bg-neutral-900 px-3 py-1.5 border border-neutral-700">
                <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
                <span className="text-xs text-neutral-400 tracking-wider">
                  SYSTEM ONLINE
                </span>
              </div>
              <h1 className="text-3xl md:text-5xl font-bold tracking-wider text-white">
                INTELLIGENT WEB SCRAPING PLATFORM
              </h1>
              <p className="text-neutral-400 text-sm md:text-base leading-relaxed">
                Extract structured data from any website. Multi‑LLM
                intelligence, cost‑optimized pipelines, and operational
                transparency—built for real workloads.
              </p>
              <div className="flex flex-wrap gap-3">
                <Button
                  asChild
                  className="bg-orange-500 hover:bg-orange-600 text-white"
                >
                  <Link href="/scraping">Get Started</Link>
                </Button>
                <Button
                  asChild
                  variant="outline"
                  className="border-neutral-700 text-neutral-300 hover:bg-neutral-800"
                >
                  <Link href="/docs">View API</Link>
                </Button>
              </div>
              <div className="flex items-center gap-6 pt-2 text-xs text-neutral-500">
                <div className="flex items-center gap-2">
                  <div className="w-2 h-2 bg-white rounded-full" />
                  <span>Dynamic Content</span>
                </div>
                <div className="flex items-center gap-2">
                  <div className="w-2 h-2 bg-orange-500 rounded-full" />
                  <span>Schema Enforcement</span>
                </div>
                <div className="flex items-center gap-2">
                  <div className="w-2 h-2 bg-neutral-500 rounded-full" />
                  <span>Multi‑LLM Failover</span>
                </div>
              </div>
            </div>
            <div className="relative">
              <div className="relative aspect-square">
                <div className="absolute inset-0 rounded-full border-2 border-white/40 opacity-60 animate-pulse" />
                <div className="absolute inset-2 rounded-full border border-white/30" />
                <div className="absolute inset-6 rounded-full border border-white/20" />
                <div className="absolute inset-0 flex items-center justify-center">
                  <div className="w-full h-px bg-white/30" />
                </div>
                <div className="absolute inset-0 flex items-center justify-center rotate-90">
                  <div className="w-full h-px bg-white/20" />
                </div>
                <div className="absolute inset-0 grid grid-cols-6 grid-rows-6 opacity-10">
                  {GRID_CELLS.map((id) => (
                    <div key={id} className="border border-white/50" />
                  ))}
                </div>
              </div>
              <div className="absolute -bottom-3 -left-3">
                <Badge className="bg-neutral-900 text-neutral-300 border border-neutral-700">
                  v0.1 • CLASSIFIED
                </Badge>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="grid gap-6 md:grid-cols-2">
          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                WEB CONTENT EXTRACTION
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm text-neutral-300">
              <div className="flex items-start gap-3">
                <Globe className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Dynamic & Interactive</div>
                  <div className="text-neutral-400">
                    Handle JS-heavy pages, modals, pagination, and sessions.
                  </div>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <Layers className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Content Area Intelligence</div>
                  <div className="text-neutral-400">
                    Focus on signal, filter out navigation and ads.
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                UNIVERSAL SCHEMA
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm text-neutral-300">
              <div className="flex items-start gap-3">
                <Layers className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Flexible & Enforced</div>
                  <div className="text-neutral-400">
                    Nested structures, types, and validation with auto
                    conversion.
                  </div>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <Zap className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Smart Compression</div>
                  <div className="text-neutral-400">
                    Token‑aware prompts reduce cost by 20–40%.
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                MULTI‑LLM INTELLIGENCE
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm text-neutral-300">
              <div className="flex items-start gap-3">
                <Brain className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Provider Selection</div>
                  <div className="text-neutral-400">
                    OpenAI, Anthropic, Gemini, Azure, NIM, Together, and more.
                  </div>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <Zap className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Automatic Failover</div>
                  <div className="text-neutral-400">
                    Seamless retries across providers to maintain uptime.
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                PROCESSING MODES
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm text-neutral-300">
              <div className="flex items-start gap-3">
                <Globe className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Single URL & Bulk</div>
                  <div className="text-neutral-400">
                    Synchronous, queues, and webhook‑based async.
                  </div>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <Server className="w-4 h-4 text-white mt-0.5" />
                <div>
                  <div className="text-white">Cost‑Aware Batches</div>
                  <div className="text-neutral-400">
                    Batch APIs and caching for throughput and savings.
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-6 pb-16 md:pb-24">
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              OPERATIONAL TRANSPARENCY
            </CardTitle>
          </CardHeader>
          <CardContent className="grid gap-6 md:grid-cols-3 text-sm">
            <div className="space-y-1">
              <div className="text-neutral-400">Cost Tracking</div>
              <div className="text-white">
                Tokens, providers, and savings—by job and time.
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-neutral-400">Provider Analytics</div>
              <div className="text-white">
                Latency, success, and quality to optimize routing.
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-neutral-400">Reliability</div>
              <div className="text-white">
                Graceful retries, rate limiting, and ethical scraping.
              </div>
            </div>
          </CardContent>
        </Card>
      </section>
    </main>
  );
}
