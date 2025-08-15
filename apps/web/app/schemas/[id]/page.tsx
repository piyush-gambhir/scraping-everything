"use client";

import { useParams } from "next/navigation";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";

export default function SchemaDetailPage() {
  const params = useParams<{ id: string }>();
  const id = params?.id ?? "schema";
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            SCHEMA DETAIL
          </span>
        </div>
        <div className="flex items-center justify-between mb-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">{id}</h1>
          <Button className="bg-orange-500 hover:bg-orange-600 text-white">
            Save
          </Button>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              EDITOR
            </CardTitle>
          </CardHeader>
          <CardContent>
            <textarea
              className="min-h-[50vh] w-full rounded-md bg-neutral-800 border border-neutral-600 text-sm text-white shadow-xs focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] p-3 outline-none"
              placeholder='{\n  "title": "string"\n}'
            ></textarea>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
