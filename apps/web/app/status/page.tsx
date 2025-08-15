"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  CheckCircle,
  AlertTriangle,
  Cpu,
  Network,
  Database,
} from "lucide-react";

export default function StatusPage() {
  const tiles = [
    { title: "API", status: "operational", icon: CheckCircle },
    { title: "Workers", status: "operational", icon: Cpu },
    { title: "Queue", status: "degraded", icon: Network },
    { title: "DB", status: "operational", icon: Database },
  ] as const;
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            STATUS
          </span>
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {tiles.map((t) => (
            <Card key={t.title} className="bg-neutral-900 border-neutral-700">
              <CardHeader className="pb-2">
                <CardTitle className="text-sm text-white tracking-wider flex items-center gap-2">
                  <t.icon
                    className={
                      t.status === "operational"
                        ? "text-white w-4 h-4"
                        : "text-orange-500 w-4 h-4"
                    }
                  />
                  {t.title}
                </CardTitle>
              </CardHeader>
              <CardContent className="text-xs">
                <span
                  className={
                    t.status === "operational"
                      ? "text-white"
                      : "text-orange-500"
                  }
                >
                  {t.status.toUpperCase()}
                </span>
                {t.status !== "operational" && (
                  <div className="mt-1 flex items-center gap-1 text-neutral-400">
                    <AlertTriangle className="w-3 h-3 text-orange-500" />
                    Increased latency observed
                  </div>
                )}
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </main>
  );
}
