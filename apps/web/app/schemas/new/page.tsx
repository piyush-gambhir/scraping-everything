"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useToast } from "@/components/common/ToastProvider";
import { useState } from "react";

export default function NewSchemaPage() {
  const { show } = useToast();
  const [templateOpen, setTemplateOpen] = useState(false);
  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            NEW SCHEMA
          </span>
        </div>
        <div className="flex items-center justify-between mb-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">
            Create Schema
          </h1>
          <div className="flex items-center gap-2">
            <div className="relative">
              <button
                type="button"
                className="rounded-md border border-neutral-700 px-3 py-2 text-xs text-neutral-300 hover:bg-neutral-800"
                onClick={() => setTemplateOpen((v) => !v)}
              >
                Templates
              </button>
              {templateOpen && (
                <div className="absolute right-0 mt-2 min-w-44 rounded-md border border-neutral-800 bg-neutral-950 shadow-xl">
                  <ul className="py-1 text-sm">
                    {["Product", "Article", "Listing"].map((t) => (
                      <li key={t}>
                        <button
                          type="button"
                          className="block w-full px-3 py-2 text-left text-neutral-300 hover:text-white hover:bg-neutral-900"
                          onClick={() => {
                            setTemplateOpen(false);
                            show(`Loaded ${t} template`);
                          }}
                        >
                          {t}
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
            <Button
              className="bg-orange-500 hover:bg-orange-600 text-white"
              onClick={() => show("Schema saved")}
            >
              Save
            </Button>
          </div>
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
              placeholder='{
  "title": "string"
}'
            ></textarea>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
