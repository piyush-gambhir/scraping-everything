"use client";

import { useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/components/auth/AuthContext";

export default function SettingsPage() {
  const { isAuthenticated } = useAuth();
  const [apiKey, setApiKey] = useState("");
  const [saved, setSaved] = useState(false);

  if (!isAuthenticated) {
    return (
      <main className="min-h-[calc(100vh-56px-56px)] flex items-center">
        <div className="mx-auto max-w-2xl px-6 text-center">
          <div className="text-sm text-neutral-400">
            Login to manage settings
          </div>
        </div>
      </main>
    );
  }

  function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setSaved(true);
    setTimeout(() => setSaved(false), 1000);
  }

  return (
    <main className="min-h-screen">
      <div className="mx-auto max-w-6xl px-6 py-12 md:py-16">
        <div className="mb-8 flex items-center gap-2">
          <div className="w-2 h-2 bg-white rounded-full animate-pulse" />
          <span className="text-xs text-neutral-400 tracking-wider">
            SETTINGS
          </span>
        </div>
        <Card className="bg-neutral-900 border-neutral-700">
          <CardHeader className="pb-3">
            <CardTitle className="text-sm text-neutral-300 tracking-wider">
              API Key
            </CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleSave} className="space-y-4">
              <div>
                <label htmlFor="api-key" className="text-xs text-neutral-400">
                  Your API Key
                </label>
                <Input
                  id="api-key"
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  placeholder="sk-..."
                  className="mt-1 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                />
              </div>
              <Button
                type="submit"
                className="bg-orange-500 hover:bg-orange-600 text-white"
              >
                {saved ? "Saved" : "Save"}
              </Button>
            </form>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
