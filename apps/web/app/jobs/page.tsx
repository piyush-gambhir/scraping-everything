"use client";

import Link from "next/link";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { useAuth } from "@/components/auth/AuthContext";
import { Globe, Loader2, CheckCircle, AlertTriangle } from "lucide-react";

const MOCK = [
  {
    id: "job_01",
    url: "https://example.com/1",
    status: "completed",
    createdAt: "2025-06-25 10:21",
    items: 12,
  },
  {
    id: "job_02",
    url: "https://example.com/2",
    status: "running",
    createdAt: "2025-06-25 10:45",
    items: 0,
  },
  {
    id: "job_03",
    url: "https://example.com/3",
    status: "failed",
    createdAt: "2025-06-24 19:02",
    items: 0,
  },
] as const;

export default function JobsPage() {
  const { isAuthenticated } = useAuth();
  if (!isAuthenticated) {
    return (
      <main className="min-h-[calc(100vh-56px-56px)] flex items-center">
        <div className="mx-auto max-w-2xl px-6 text-center">
          <div className="text-sm text-neutral-400">Login to view jobs</div>
          <Button
            asChild
            className="mt-3 bg-orange-500 hover:bg-orange-600 text-white"
          >
            <Link href="/login">Login</Link>
          </Button>
        </div>
      </main>
    );
  }
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">JOBS</span>
        </div>
        <div className="flex items-center justify-between mb-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">
            Recent Jobs
          </h1>
          <Button
            asChild
            variant="outline"
            className="border-neutral-700 text-neutral-300 hover:bg-neutral-800"
          >
            <Link href="/scraping">New Job</Link>
          </Button>
        </div>
        <div className="grid gap-4">
          {MOCK.map((job) => (
            <Card key={job.id} className="bg-neutral-900 border-neutral-700">
              <CardHeader className="pb-2">
                <div className="flex items-start justify-between">
                  <div>
                    <CardTitle className="text-sm text-white tracking-wider">
                      {job.id}
                    </CardTitle>
                    <div className="text-xs text-neutral-400">
                      {job.createdAt}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    {job.status === "completed" && (
                      <CheckCircle className="w-4 h-4 text-white" />
                    )}
                    {job.status === "running" && (
                      <Loader2 className="w-4 h-4 text-orange-500 animate-spin" />
                    )}
                    {job.status === "failed" && (
                      <AlertTriangle className="w-4 h-4 text-red-500" />
                    )}
                    <Badge
                      className={
                        job.status === "completed"
                          ? "bg-white/20 text-white"
                          : job.status === "running"
                          ? "bg-orange-500/20 text-orange-500"
                          : "bg-red-500/20 text-red-500"
                      }
                    >
                      {job.status.toUpperCase()}
                    </Badge>
                  </div>
                </div>
              </CardHeader>
              <CardContent className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-sm text-neutral-300">
                  <Globe className="w-4 h-4" />
                  <span className="truncate max-w-[60vw] md:max-w-[40vw]">
                    {job.url}
                  </span>
                </div>
                <div className="text-xs text-neutral-400">
                  Items: {job.items}
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </main>
  );
}
