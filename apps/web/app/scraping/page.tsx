"use client";

import React, { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Globe, FileJson, Link as LinkIcon, Zap, Code2 } from "lucide-react";

type ProcessingMode = "single" | "async";

import { useAuth } from "@/components/auth/AuthContext";
import Link from "next/link";
// Local lightweight drawer (implemented at bottom)

export default function ScrapingPage() {
  const { isAuthenticated } = useAuth();
  const [url, setUrl] = useState("");
  const [schema, setSchema] = useState(`{
  "title": "string",
  "price": "number",
  "inStock": "boolean"
}`);
  const [mode, setMode] = useState<ProcessingMode>("single");
  const [webhook, setWebhook] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [resultPreview, setResultPreview] = useState<string | null>(null);
  const [showDrawer, setShowDrawer] = useState(false);
  // --- Advanced customization state --------------------------------------------------
  const [excludeTags, setExcludeTags] = useState("script, .ad, #footer");
  const [includeOnlyTags, setIncludeOnlyTags] = useState("");
  const [waitForMs, setWaitForMs] = useState(1000);
  const [timeoutMs, setTimeoutMs] = useState(30000);
  const [maxAgeMs, setMaxAgeMs] = useState(14400000); // 4 hours
  const [extractMainContent, setExtractMainContent] = useState(true);
  const [parsePdf, setParsePdf] = useState(true);
  const [stealthMode, setStealthMode] = useState(false);
  const [fmtMarkdown, setFmtMarkdown] = useState(true);
  const [fmtLinks, setFmtLinks] = useState(false);
  const [fmtJson, setFmtJson] = useState(true);
  const [htmlCleaned, setHtmlCleaned] = useState(false);
  const [rawHtml, setRawHtml] = useState(false);
  const [shotViewport, setShotViewport] = useState(false);
  const [shotFull, setShotFull] = useState(false);
  // Newly added advanced options
  const [userAgent, setUserAgent] = useState(
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"
  );
  const [acceptLanguage, setAcceptLanguage] = useState("en-US,en;q=0.9");
  const [emulateDevice, setEmulateDevice] = useState<"desktop" | "mobile">(
    "desktop"
  );
  const [proxyRegion, setProxyRegion] = useState("");
  const [retries, setRetries] = useState(2);
  const [followRedirects, setFollowRedirects] = useState(true);
  const [disableJs, setDisableJs] = useState(false);
  const [viewportWidth, setViewportWidth] = useState(1280);
  const [viewportHeight, setViewportHeight] = useState(800);
  // -----------------------------------------------------------------------------------

  const isAsync = mode === "async";

  // Build cURL with advanced options
  const payloadForRequest = useMemo(
    () => ({
      url,
      schema: safeTryParse(schema) ?? schema,
      mode,
      ...(isAsync && webhook ? { webhook } : {}),
      options: {
        excludeTags: listFromCSV(excludeTags),
        includeOnlyTags: listFromCSV(includeOnlyTags),
        waitForMs,
        timeoutMs,
        maxAgeMs,
        extractMainContent,
        parsePdf,
        stealthMode,
        outputFormats: {
          markdown: fmtMarkdown,
          links: fmtLinks,
          json: fmtJson,
        },
        htmlTypes: { cleaned: htmlCleaned, raw: rawHtml },
        screenshot: { viewport: shotViewport, fullPage: shotFull },
        browser: { userAgent, acceptLanguage, device: emulateDevice },
        proxyRegion: proxyRegion || undefined,
        retries,
        followRedirects,
        disableJs,
        viewport: { width: viewportWidth, height: viewportHeight },
      },
    }),
    [
      url,
      schema,
      mode,
      webhook,
      isAsync,
      excludeTags,
      includeOnlyTags,
      waitForMs,
      timeoutMs,
      maxAgeMs,
      extractMainContent,
      parsePdf,
      stealthMode,
      fmtMarkdown,
      fmtLinks,
      fmtJson,
      htmlCleaned,
      rawHtml,
      shotViewport,
      shotFull,
      userAgent,
      acceptLanguage,
      emulateDevice,
      proxyRegion,
      retries,
      followRedirects,
      disableJs,
      viewportWidth,
      viewportHeight,
    ]
  );

  const apiCurl = useMemo(() => {
    const payload = {
      ...payloadForRequest,
    };
    const body = JSON.stringify(payload, null, 2).replace(/'/g, "'\\''");
    return `curl -X POST https://api.your-domain.com/scrape \\\n  -H 'Content-Type: application/json' \\\n  -H 'Authorization: Bearer <API_KEY>' \\\n  -d '${body}'`;
  }, [payloadForRequest]);

  const jsonPayloadSnippet = useMemo(
    () => JSON.stringify(payloadForRequest, null, 2),
    [payloadForRequest]
  );

  const pythonSnippet = useMemo(
    () =>
      `# pip install your-sdk\nimport asyncio\nfrom your_sdk import ScraperClient\n\nasync def main():\n    client = ScraperClient(api_key='YOUR_API_KEY')\n    resp = await client.scrape_url(\n        url='${
        url || "https://example.com"
      }',\n        schema=${JSON.stringify(
        safeTryParse(schema) ?? schema
      )},\n        options=${JSON.stringify(
        payloadForRequest.options,
        null,
        2
      )}\n    )\n    print(resp)\n\nasyncio.run(main())`,
    [url, schema, payloadForRequest.options]
  );

  const nodeSnippet = useMemo(
    () =>
      `import fetch from 'node-fetch';\n\nconst payload = ${JSON.stringify(
        payloadForRequest,
        null,
        2
      )};\n\nconst res = await fetch('https://api.your-domain.com/scrape',{\n  method:'POST',\n  headers:{\n    'Content-Type':'application/json',\n    'Authorization':'Bearer YOUR_API_KEY'\n  },\n  body: JSON.stringify(payload)\n});\nconst data = await res.json();\nconsole.log(data);`,
    [payloadForRequest]
  );

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setIsSubmitting(true);
    setResultPreview(null);
    try {
      await new Promise((r) => setTimeout(r, 800));
      setResultPreview(
        JSON.stringify(
          {
            title: "Example Product",
            price: 199.99,
            inStock: true,
            _meta: { provider: "auto", tokensSavedPct: 31 },
          },
          null,
          2
        )
      );
    } finally {
      setIsSubmitting(false);
    }
  }

  if (!isAuthenticated) {
    return (
      <main className="min-h-[calc(100vh-56px-56px)] flex items-center">
        <div className="mx-auto max-w-2xl px-6 text-center space-y-4">
          <h1 className="text-2xl font-bold tracking-wider text-white">
            Login required
          </h1>
          <p className="text-neutral-400 text-sm">
            Please sign in to submit scraping requests.
          </p>
          <Button
            asChild
            className="bg-orange-500 hover:bg-orange-600 text-white"
          >
            <Link href="/login">Go to Login</Link>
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
          <span className="text-xs text-neutral-400 tracking-wider">
            SCRAPING REQUEST
          </span>
        </div>

        <h1 className="text-2xl md:text-3xl font-bold tracking-wider text-white mb-2">
          Submit a scraping job
        </h1>
        <p className="text-neutral-400 text-sm md:text-base mb-8">
          Provide a URL and desired output schema. The platform selects the
          optimal LLM and mode to extract structured data with type enforcement
          and validation.
        </p>

        <div className="">
          <Card className="bg-neutral-900 border-neutral-700">
            <CardHeader className="pb-3 flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
              <CardTitle className="text-sm text-neutral-300 tracking-wider flex items-center gap-2">
                <span>REQUEST</span>
              </CardTitle>
              <div className="flex items-center gap-2 md:self-start">
                <Button
                  form="scrape-form"
                  type="submit"
                  className="bg-orange-500 hover:bg-orange-600 text-white h-8 px-4 text-xs"
                  disabled={isSubmitting}
                >
                  {isSubmitting ? "Scraping…" : "Scrape"}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  className="border-neutral-700 text-neutral-300 hover:bg-neutral-800 h-8 px-4 text-xs"
                  onClick={() => setShowDrawer(true)}
                >
                  <Code2 className="w-3.5 h-3.5 mr-1" /> Get Code
                </Button>
              </div>
            </CardHeader>
            <CardContent className="space-y-5">
              <form
                id="scrape-form"
                onSubmit={handleSubmit}
                className="space-y-5"
              >
                <div className="space-y-2">
                  <label
                    htmlFor="target-url"
                    className="text-xs text-neutral-400"
                  >
                    Target URL
                  </label>
                  <div className="relative">
                    <LinkIcon className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-neutral-400" />
                    <Input
                      id="target-url"
                      name="url"
                      value={url}
                      onChange={(e) => setUrl(e.target.value)}
                      placeholder="https://example.com/product/123"
                      className="pl-9 bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                      required
                      type="url"
                      aria-invalid={url.trim() === ""}
                    />
                  </div>
                </div>

                <div className="space-y-2">
                  <label
                    htmlFor="schema-json"
                    className="text-xs text-neutral-400"
                  >
                    Output Schema (JSON)
                  </label>
                  <div className="relative">
                    <FileJson className="absolute left-3 top-3 w-4 h-4 text-neutral-400" />
                    <textarea
                      id="schema-json"
                      name="schema"
                      value={schema}
                      onChange={(e) => setSchema(e.target.value)}
                      className="min-h-36 w-full rounded-md bg-neutral-800 border border-neutral-600 text-sm text-white shadow-xs focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] p-8 pt-2 outline-none"
                      spellCheck={false}
                      aria-label="Output schema in JSON"
                    />
                  </div>
                </div>

                <div
                  className="grid gap-3 sm:grid-cols-2"
                  role="radiogroup"
                  aria-label="Processing mode"
                >
                  <ModeOption
                    label="Single"
                    description="Synchronous for quick results"
                    value="single"
                    active={mode === "single"}
                    onClick={() => setMode("single")}
                    icon={<Globe className="w-4 h-4" />}
                  />
                  <ModeOption
                    label="Async"
                    description="Webhook on completion"
                    value="async"
                    active={mode === "async"}
                    onClick={() => setMode("async")}
                    icon={<Zap className="w-4 h-4" />}
                  />
                </div>

                {isAsync && (
                  <div className="space-y-2">
                    <label
                      htmlFor="webhook-url"
                      className="text-xs text-neutral-400"
                    >
                      Webhook URL
                    </label>
                    <Input
                      id="webhook-url"
                      name="webhook"
                      value={webhook}
                      onChange={(e) => setWebhook(e.target.value)}
                      placeholder="https://your.app/webhooks/scrape"
                      className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                      type="url"
                    />
                  </div>
                )}

                {/* Action buttons moved to header */}
                <div className="space-y-5 border-t border-neutral-800 pt-5">
                  <div className="flex items-center gap-2">
                    <div className="w-2 h-2 bg-orange-500 rounded-full" />
                    <h2 className="text-xs tracking-wider text-neutral-400">
                      ADVANCED OPTIONS
                    </h2>
                  </div>
                  <div className="grid gap-4 md:grid-cols-2">
                    <div className="space-y-2">
                      <label
                        className="text-xs text-neutral-400"
                        htmlFor="exclude-tags"
                      >
                        Exclude Tags (comma separated)
                      </label>
                      <Input
                        id="exclude-tags"
                        value={excludeTags}
                        onChange={(e) => setExcludeTags(e.target.value)}
                        placeholder="script, .ads, #footer"
                        className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                      />
                    </div>
                    <div className="space-y-2">
                      <label
                        className="text-xs text-neutral-400"
                        htmlFor="include-tags"
                      >
                        Include Only Tags
                      </label>
                      <Input
                        id="include-tags"
                        value={includeOnlyTags}
                        onChange={(e) => setIncludeOnlyTags(e.target.value)}
                        placeholder="article, main"
                        className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                      />
                    </div>
                    <NumberField
                      label="Wait For (ms)"
                      value={waitForMs}
                      setValue={setWaitForMs}
                      min={0}
                      step={100}
                    />
                    <NumberField
                      label="Timeout (ms)"
                      value={timeoutMs}
                      setValue={setTimeoutMs}
                      min={1000}
                      step={500}
                    />
                    <NumberField
                      label="Max Age Cache (ms)"
                      value={maxAgeMs}
                      setValue={setMaxAgeMs}
                      min={0}
                      step={60000}
                      className="md:col-span-2"
                    />
                  </div>
                  <div className="grid gap-6 md:grid-cols-3">
                    <fieldset className="space-y-3 md:col-span-1">
                      <legend className="text-xs text-neutral-400">
                        PAGE OPTIONS
                      </legend>
                      <ToggleRow
                        label="Extract only main content"
                        checked={extractMainContent}
                        onChange={setExtractMainContent}
                      />
                      <ToggleRow
                        label="Parse PDF files"
                        checked={parsePdf}
                        onChange={setParsePdf}
                      />
                      <ToggleRow
                        label="Use stealth mode"
                        checked={stealthMode}
                        onChange={setStealthMode}
                        helper="Higher success on protected sites (extra cost)"
                      />
                    </fieldset>
                    <fieldset className="space-y-3">
                      <legend className="text-xs text-neutral-400">
                        OUTPUT FORMATS
                      </legend>
                      <ToggleRow
                        label="Markdown"
                        checked={fmtMarkdown}
                        onChange={setFmtMarkdown}
                      />
                      <ToggleRow
                        label="Links"
                        checked={fmtLinks}
                        onChange={setFmtLinks}
                      />
                      <ToggleRow
                        label="JSON"
                        checked={fmtJson}
                        onChange={setFmtJson}
                      />
                    </fieldset>
                    <fieldset className="space-y-3">
                      <legend className="text-xs text-neutral-400">
                        HTML / SCREENSHOTS
                      </legend>
                      <ToggleRow
                        label="HTML (cleaned)"
                        checked={htmlCleaned}
                        onChange={setHtmlCleaned}
                      />
                      <ToggleRow
                        label="Raw HTML"
                        checked={rawHtml}
                        onChange={setRawHtml}
                      />
                      <ToggleRow
                        label="Screenshot: viewport"
                        checked={shotViewport}
                        onChange={setShotViewport}
                      />
                      <ToggleRow
                        label="Screenshot: full page"
                        checked={shotFull}
                        onChange={setShotFull}
                      />
                    </fieldset>
                    <fieldset className="space-y-3 md:col-span-3 border-t border-neutral-800 pt-4">
                      <legend className="text-xs text-neutral-400">
                        BROWSER / NETWORK
                      </legend>
                      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                        <div className="space-y-2">
                          <label
                            className="text-xs text-neutral-400"
                            htmlFor="ua"
                          >
                            User Agent
                          </label>
                          <Input
                            id="ua"
                            value={userAgent}
                            onChange={(e) => setUserAgent(e.target.value)}
                            className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                            placeholder="Custom UA"
                          />
                        </div>
                        <div className="space-y-2">
                          <label
                            className="text-xs text-neutral-400"
                            htmlFor="al"
                          >
                            Accept-Language
                          </label>
                          <Input
                            id="al"
                            value={acceptLanguage}
                            onChange={(e) => setAcceptLanguage(e.target.value)}
                            className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                          />
                        </div>
                        <div className="space-y-2">
                          <label
                            className="text-xs text-neutral-400"
                            htmlFor="device"
                          >
                            Device
                          </label>
                          <select
                            id="device"
                            value={emulateDevice}
                            onChange={(e) =>
                              setEmulateDevice(
                                e.target.value as "desktop" | "mobile"
                              )
                            }
                            className="h-9 w-full rounded-md bg-neutral-800 border border-neutral-600 text-xs text-white px-3"
                          >
                            <option value="desktop">Desktop</option>
                            <option value="mobile">Mobile</option>
                          </select>
                        </div>
                        <div className="space-y-2">
                          <label
                            className="text-xs text-neutral-400"
                            htmlFor="proxy-region"
                          >
                            Proxy Region
                          </label>
                          <Input
                            id="proxy-region"
                            value={proxyRegion}
                            onChange={(e) => setProxyRegion(e.target.value)}
                            placeholder="us-east, eu-west..."
                            className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
                          />
                        </div>
                        <NumberField
                          label="Retries"
                          value={retries}
                          setValue={setRetries}
                          min={0}
                          max={5}
                          step={1}
                        />
                        <div className="grid grid-cols-2 gap-4 lg:col-span-3">
                          <NumberField
                            label="Viewport Width"
                            value={viewportWidth}
                            setValue={setViewportWidth}
                            min={200}
                            max={4000}
                            step={10}
                          />
                          <NumberField
                            label="Viewport Height"
                            value={viewportHeight}
                            setValue={setViewportHeight}
                            min={200}
                            max={4000}
                            step={10}
                          />
                        </div>
                        <div className="flex flex-col gap-3 lg:col-span-3">
                          <div className="flex flex-wrap gap-6">
                            <ToggleRow
                              label="Follow redirects"
                              checked={followRedirects}
                              onChange={setFollowRedirects}
                            />
                            <ToggleRow
                              label="Disable JavaScript"
                              checked={disableJs}
                              onChange={setDisableJs}
                              helper="Faster, but dynamic content might be missing"
                            />
                          </div>
                        </div>
                      </div>
                    </fieldset>
                  </div>
                  <p className="text-[10px] text-neutral-500 leading-relaxed">
                    Unselected output formats are skipped. Set Max Age to 0 for
                    a fresh render. Stealth & PDF parsing may cost more.
                  </p>
                </div>
              </form>
            </CardContent>
          </Card>
        </div>
      </div>
      <Drawer
        open={showDrawer}
        onClose={() => setShowDrawer(false)}
        title="API Code Snippets"
      >
        <CodeTabs
          python={pythonSnippet}
          node={nodeSnippet}
          curl={apiCurl}
          payload={jsonPayloadSnippet}
          responseSample={resultPreview}
          submitting={isSubmitting}
        />
      </Drawer>
    </main>
  );
}

function ModeOption({
  label,
  description,
  value,
  active,
  onClick,
  icon,
}: Readonly<{
  label: string;
  description: string;
  value: ProcessingMode;
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
}>) {
  const id = `mode-${value}`;
  return (
    <div>
      <input
        id={id}
        name="processing-mode"
        type="radio"
        className="sr-only"
        checked={active}
        onChange={onClick}
      />
      <label
        aria-label={`${label} mode`}
        htmlFor={id}
        className={`block cursor-pointer rounded-md border p-3 transition-colors ${
          active
            ? "bg-neutral-800 border-orange-500/50 text-white"
            : "bg-neutral-900 border-neutral-700 text-neutral-300 hover:bg-neutral-800"
        }`}
      >
        <div className="flex items-start gap-2">
          <div className="mt-0.5 text-white">{icon}</div>
          <div>
            <div className="text-sm font-medium tracking-wide">{label}</div>
            <div className="text-xs text-neutral-400">{description}</div>
          </div>
        </div>
      </label>
    </div>
  );
}

// Processing components removed

// ResultCard removed per new design (no right result pane)

function safeTryParse(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

// Helpers & small components ----------------------------------------------------------
function listFromCSV(v: string): string[] | undefined {
  const arr = v
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  return arr.length ? arr : undefined;
}

type NumberFieldProps = Readonly<{
  label: string;
  value: number;
  setValue: (v: number) => void;
  min?: number;
  max?: number;
  step?: number;
  className?: string;
}>;
function NumberField({
  label,
  value,
  setValue,
  min,
  max,
  step,
  className,
}: NumberFieldProps) {
  return (
    <div className={`space-y-2 ${className ?? ""}`.trim()}>
      <label className="text-xs text-neutral-400">{label}</label>
      <Input
        type="number"
        value={value}
        onChange={(e) => setValue(Number(e.target.value))}
        min={min}
        max={max}
        step={step}
        className="bg-neutral-800 border-neutral-600 text-white placeholder-neutral-400"
      />
    </div>
  );
}

type ToggleRowProps = Readonly<{
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  helper?: string;
}>;
function ToggleRow({ label, checked, onChange, helper }: ToggleRowProps) {
  const id = `toggle-${label.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;
  return (
    <div className="flex items-start gap-2 group">
      <label
        htmlFor={id}
        className="relative mt-0.5 inline-flex items-center select-none cursor-pointer"
      >
        <input
          id={id}
          type="checkbox"
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
          className="peer sr-only"
        />
        <span className="h-4 w-4 inline-flex items-center justify-center rounded-sm border border-neutral-600 bg-neutral-800 transition-colors peer-focus-visible:outline-none peer-focus-visible:ring-2 peer-focus-visible:ring-orange-500 peer-focus-visible:ring-offset-0 peer-checked:border-orange-500/70 peer-checked:bg-orange-500 text-[10px] text-white">
          {checked && (
            <svg
              viewBox="0 0 24 24"
              className="h-3 w-3"
              stroke="currentColor"
              strokeWidth="3"
              fill="none"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M20 6 9 17l-5-5" />
            </svg>
          )}
        </span>
      </label>
      <label
        htmlFor={id}
        className="text-xs text-neutral-300 leading-snug cursor-pointer select-none"
      >
        <span className="block group-hover:text-white transition-colors">
          {label}
        </span>
        {helper && (
          <span className="block text-[10px] text-neutral-500 mt-0.5">
            {helper}
          </span>
        )}
      </label>
    </div>
  );
}
// -------------------------------------------------------------------------------------

// Drawer & CodeTabs components
function Drawer({
  open,
  onClose,
  title,
  children,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  title: string;
  children: React.ReactNode;
}>) {
  const escHandler = (e: KeyboardEvent) => {
    if (e.key === "Escape") onClose();
  };
  React.useEffect(() => {
    if (!open) return;
    document.addEventListener("keydown", escHandler);
    const originalOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", escHandler);
      document.body.style.overflow = originalOverflow;
    };
  }, [open, onClose]);
  if (!open) return null;
  return (
    <dialog open className="fixed inset-0 z-50 flex bg-transparent p-0 m-0">
      <button
        type="button"
        aria-label="Close code drawer"
        onClick={onClose}
        className="flex-1 bg-black/50 backdrop-blur-sm focus-visible:outline-none"
      />
      <div className="w-full max-w-xl h-full bg-neutral-950 border-l border-neutral-800 flex flex-col shadow-xl animate-in slide-in-from-right duration-200">
        <div className="p-4 border-b border-neutral-800 flex items-center justify-between gap-4">
          <h2 className="text-sm font-semibold tracking-wider text-neutral-200">
            {title}
          </h2>
          <div className="flex items-center gap-2">
            <button
              onClick={onClose}
              className="text-neutral-400 hover:text-white text-xs rounded px-2 py-1 border border-transparent hover:border-neutral-700"
            >
              Close
            </button>
          </div>
        </div>
        <div className="flex-1 overflow-auto p-4 space-y-4">{children}</div>
      </div>
    </dialog>
  );
}

function CodeTabs({
  python,
  node,
  curl,
  payload,
  responseSample,
  submitting,
}: Readonly<{
  python: string;
  node: string;
  curl: string;
  payload: string;
  responseSample: string | null;
  submitting: boolean;
}>) {
  const [tab, setTab] = useState<"python" | "node" | "curl" | "payload">(
    "python"
  );
  const tabs: { key: "python" | "node" | "curl" | "payload"; label: string }[] =
    [
      { key: "python", label: "Python" },
      { key: "node", label: "Node" },
      { key: "curl", label: "cURL" },
      { key: "payload", label: "Payload" },
    ];
  let code: string = python;
  if (tab === "node") code = node;
  else if (tab === "curl") code = curl;
  else if (tab === "payload") code = payload;

  function copy(text: string) {
    navigator.clipboard.writeText(text).catch(() => {});
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 text-xs">
        {tabs.map((t) => (
          <button
            key={t.key}
            onClick={() => setTab(t.key)}
            className={`px-3 py-1 rounded-md border transition-colors ${
              tab === t.key
                ? "bg-neutral-800 border-neutral-600 text-white"
                : "bg-neutral-900 border-neutral-700 text-neutral-400 hover:text-white hover:border-neutral-600"
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div className="relative">
        <button
          onClick={() => copy(code)}
          className="absolute top-2 right-2 text-[10px] px-2 py-1 rounded border border-neutral-700 bg-neutral-800/70 hover:bg-neutral-700 text-neutral-300"
        >
          Copy
        </button>
        <pre className="text-[11px] leading-relaxed whitespace-pre overflow-auto bg-neutral-900 border border-neutral-800 rounded-md p-4 text-neutral-200">
          {code}
        </pre>
      </div>
      <div>
        <div className="flex items-center justify-between mb-1">
          <div className="text-xs text-neutral-400">Sample Response</div>
          {responseSample && (
            <button
              onClick={() => copy(responseSample)}
              className="text-[10px] px-2 py-0.5 rounded border border-neutral-700 bg-neutral-800/70 hover:bg-neutral-700 text-neutral-300"
            >
              Copy
            </button>
          )}
        </div>
        <pre className="text-[11px] whitespace-pre-wrap break-words bg-neutral-900 border border-neutral-800 rounded-md p-4 text-neutral-300 min-h-32">
          {submitting
            ? "Submitting request..."
            : responseSample ||
              '{\n  "success": true,\n  "data": { /* ... */ }\n}'}
        </pre>
      </div>
    </div>
  );
}
