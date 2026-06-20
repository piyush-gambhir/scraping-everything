"use client";

import { useParams } from "next/navigation";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { CodeBlock } from "@/components/common/CodeBlock";
import Link from "next/link";

export default function JobDetailPage() {
  const params = useParams<{ id: string }>();
  const jobId = params?.id;
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            JOB DETAIL
          </span>
        </div>
        <div className="flex items-center justify-between mb-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">
            {jobId}
          </h1>
          <Button
            asChild
            variant="outline"
            className="border-neutral-700 text-neutral-300 hover:bg-neutral-800"
          >
            <Link href="/jobs">Back</Link>
          </Button>
        </div>
        <div className="grid gap-6 md:grid-cols-2">
          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                STATUS
              </CardTitle>
            </CardHeader>
            <CardContent className="flex items-center gap-2 text-sm">
              <Badge className="bg-white/20 text-white">COMPLETED</Badge>
            </CardContent>
          </Card>

          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                REQUEST
              </CardTitle>
            </CardHeader>
            <CardContent>
              <CodeBlock>{`{
  "url": "https://example.com/product/123",
  "schema": { "title": "string" }
}`}</CodeBlock>
            </CardContent>
          </Card>

          <Card className="bg-neutral-900 border-neutral-700 md:col-span-2">
            <CardHeader className="pb-3">
              <CardTitle className="text-sm text-neutral-300 tracking-wider">
                RESULT
              </CardTitle>
            </CardHeader>
            <CardContent>
              <CodeBlock>{`{
  "title": "Example Product",
  "_meta": { "provider": "auto" }
}`}</CodeBlock>
            </CardContent>
          </Card>
        </div>
      </div>
    </main>
  );
}
