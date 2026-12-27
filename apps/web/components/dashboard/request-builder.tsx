"use client";

import { useMemo, useState } from "react";

import { CopyButton } from "@/components/dashboard/copy-button";
import { FieldEditor } from "@/components/dashboard/field-editor";
import { PROVIDERS } from "@/lib/providers";
import { TEMPLATES, type ExtractionSchema } from "@/lib/schemas";
import { useApiUrl, useSavedSchemas } from "@/lib/storage";

const PAGE_OPTIONS = [
  {
    key: "handle_infinite_scroll",
    label: "Scroll to load more",
    help: "For pages that add content as you scroll",
    initial: false,
  },
  {
    key: "handle_pagination",
    label: "Follow pagination",
    help: "Reads up to 3 pages",
    initial: false,
  },
  {
    key: "close_modals",
    label: "Close pop-ups",
    help: "Cookie banners and dialogs",
    initial: true,
  },
  {
    key: "take_screenshot",
    label: "Take a screenshot",
    help: "Saved with the result",
    initial: false,
  },
  {
    key: "enable_caching",
    label: "Use the cache",
    help: "Reuses a recent result for the same page and schema",
    initial: true,
  },
] as const;

type OptionKey = (typeof PAGE_OPTIONS)[number]["key"];

const quote = (value: string) => value.replaceAll("'", "'\\''");

function isPageAddress(value: string) {
  try {
    const url = new URL(value);
    return /^https?:\/\//i.test(value) && !!url.hostname && !/\s/.test(value);
  } catch {
    return false;
  }
}

export function RequestBuilder() {
  const apiUrl = useApiUrl();
  const saved = useSavedSchemas();
  const [pageMode, setMode] = useState<"single" | "batch">("single");
  const [urls, setUrls] = useState(
    "https://shop.example/kettles/enamel-camp-kettle",
  );
  const [schema, setSchema] = useState<ExtractionSchema>(TEMPLATES[0]);
  const [provider, setProvider] = useState("");
  const [seconds, setSeconds] = useState("30");
  const timeout = seconds === "" ? 30 : Number(seconds);
  const [webhook, setWebhook] = useState("");
  const [format, setFormat] = useState<"curl" | "json">("curl");
  const [options, setOptions] = useState(
    () =>
      Object.fromEntries(
        PAGE_OPTIONS.map(({ key, initial }) => [key, initial]),
      ) as Record<OptionKey, boolean>,
  );

  const urlList = urls
    .split(/\s+/)
    .map((url) => url.trim())
    .filter(Boolean);
  const mode = urlList.length > 1 ? "batch" : pageMode;
  const invalidIndex = urlList.findIndex((url) => !isPageAddress(url));
  const addressError = !urlList.length
    ? "Add at least one page address."
    : invalidIndex >= 0
      ? `Check address ${invalidIndex + 1}. Use a complete http:// or https:// URL.`
      : null;
  const fieldError = !schema.fields.length
    ? "Add at least one field."
    : schema.fields.some(({ name }) => !name.trim())
      ? "Every field needs a name."
      : null;
  const webhookError =
    mode === "batch" && webhook && !isPageAddress(webhook)
      ? "Enter a valid webhook URL or leave it blank."
      : null;
  const timeoutError =
    !Number.isInteger(timeout) || timeout < 5 || timeout > 300
      ? "Choose a timeout between 5 and 300 whole seconds."
      : null;
  const problem = addressError || fieldError || webhookError || timeoutError;

  const body = useMemo(() => {
    const changed = Object.fromEntries(
      PAGE_OPTIONS.filter(({ key, initial }) => options[key] !== initial).map(
        ({ key }) => [key, options[key]],
      ),
    );
    return JSON.stringify(
      {
        urls: urlList,
        schema: {
          name: schema.name,
          description: schema.description,
          fields: schema.fields,
        },
        ...(provider && { preferred_provider: provider }),
        ...(timeout !== 30 && { timeout }),
        ...changed,
        ...(mode === "batch" && webhook && { webhook_url: webhook }),
      },
      null,
      2,
    );
  }, [mode, options, provider, schema, timeout, urlList, webhook]);

  const path =
    mode === "single" ? "/platform/extract" : "/platform/extract/batch";
  const curl = `curl "${apiUrl}/api/v1${path}" \\
  -H "Content-Type: application/json" \\
  -d '${quote(body)}'`;
  const output = format === "curl" ? curl : body;

  return (
    <div className="grid gap-8 xl:grid-cols-[minmax(0,1fr)_minmax(0,26rem)]">
      <form
        className="min-w-0 space-y-10"
        onSubmit={(event) => event.preventDefault()}
      >
        <section aria-labelledby="pages-heading">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <h2 id="pages-heading" className="text-xl font-semibold">
              Pages
            </h2>
            <div
              role="group"
              aria-label="Number of pages"
              className="flex rounded-lg bg-surface-1 p-1"
            >
              {(["single", "batch"] as const).map((item) => (
                <button
                  key={item}
                  type="button"
                  aria-pressed={mode === item}
                  disabled={item === "single" && urlList.length > 1}
                  onClick={() => setMode(item)}
                  className="focus-ring disabled:opacity-50 h-8 rounded-md px-3.5 text-sm text-muted-foreground aria-pressed:bg-surface-2 aria-pressed:font-medium aria-pressed:text-foreground aria-pressed:shadow-sm"
                >
                  {item === "single" ? "One page" : "Many pages"}
                </button>
              ))}
            </div>
          </div>
          <label htmlFor="urls" className="field-label">
            {mode === "single"
              ? "Page address"
              : "Page addresses, one per line"}
          </label>
          <textarea
            id="urls"
            rows={mode === "batch" ? 5 : 1}
            value={urls}
            aria-invalid={!!addressError}
            aria-describedby="address-hint"
            onChange={(event) => setUrls(event.target.value)}
            spellCheck={false}
            autoCapitalize="none"
            inputMode="url"
            className="field min-h-11 resize-y text-sm!"
          />
          <p
            id="address-hint"
            className={
              addressError
                ? "mt-2 text-sm text-destructive"
                : "mt-2 text-sm text-muted-foreground"
            }
            role="status"
          >
            {addressError ??
              (urlList.length > 1
                ? urlList.length +
                  " pages in this batch. Keep one address to switch to one page."
                : "Paste multiple addresses to create a batch automatically.")}
          </p>
        </section>

        <section aria-labelledby="fields-heading">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <h2 id="fields-heading" className="text-xl font-semibold">
              Fields
            </h2>
            <label className="flex min-w-0 max-w-full items-center gap-2 text-sm">
              <span className="shrink-0">Start from</span>
              <select
                value=""
                onChange={(event) => {
                  const next = [...TEMPLATES, ...saved].find(
                    ({ name }) => name === event.target.value,
                  );
                  if (next) setSchema(next);
                }}
                className="field min-w-0 w-auto! truncate"
              >
                <option value="" disabled>
                  {schema.name}
                </option>
                {[...TEMPLATES, ...saved].map(({ name }) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <details className="settings-fold">
            <summary>Edit fields · {schema.fields.length}</summary>
            <FieldEditor
              fields={schema.fields}
              onChange={(fields) => setSchema({ ...schema, fields })}
            />
          </details>
          {fieldError && (
            <p role="alert" className="text-sm text-destructive">
              {fieldError}
            </p>
          )}
        </section>

        <details className="settings-fold">
          <summary>
            <span>
              Advanced settings
              <span className="mt-1 block text-sm font-normal text-muted-foreground">
                {PROVIDERS.find((item) => item.id === provider)?.name ??
                  "Cheapest available"}{" "}
                · {timeout}s
              </span>
            </span>
          </summary>
          {mode === "batch" ? (
            <div className="mt-4">
              <label htmlFor="webhook" className="field-label">
                Webhook address, optional
              </label>
              <input
                id="webhook"
                type="url"
                value={webhook}
                aria-invalid={!!webhookError}
                onChange={(event) => setWebhook(event.target.value)}
                placeholder="https://your-app.example/webhooks/scraping"
                className="field"
              />
            </div>
          ) : null}
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label htmlFor="provider" className="field-label">
                Provider
              </label>
              <select
                id="provider"
                value={provider}
                onChange={(event) => setProvider(event.target.value)}
                className="field"
              >
                <option value="">Cheapest available</option>
                {PROVIDERS.map(({ id, name }) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="timeout" className="field-label">
                Timeout in seconds
              </label>
              <input
                id="timeout"
                type="number"
                min={5}
                max={300}
                value={seconds}
                placeholder="30"
                aria-invalid={!!timeoutError}
                inputMode="numeric"
                onChange={(event) => setSeconds(event.target.value)}
                className="field"
              />
            </div>
          </div>
          <ul className="mt-5 rows overflow-hidden rounded-xl">
            {PAGE_OPTIONS.map(({ key, label, help }) => (
              <li key={key}>
                <label className="flex cursor-pointer items-center justify-between gap-4 px-4 py-3">
                  <span>
                    <span className="block font-medium">{label}</span>
                    <span className="text-sm text-muted-foreground">
                      {help}
                    </span>
                  </span>
                  <input
                    type="checkbox"
                    checked={options[key]}
                    onChange={(event) =>
                      setOptions({ ...options, [key]: event.target.checked })
                    }
                    className="size-[1.125rem] shrink-0 accent-brand"
                  />
                </label>
              </li>
            ))}
          </ul>
        </details>
        {(webhookError || timeoutError) && (
          <p role="alert" className="text-sm text-destructive">
            {webhookError || timeoutError}
          </p>
        )}
      </form>

      <aside className="min-w-0 xl:sticky xl:top-24 xl:self-start">
        <div className="panel overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-2 p-3">
            <div role="group" aria-label="Format" className="flex">
              {(["curl", "json"] as const).map((item) => (
                <button
                  key={item}
                  type="button"
                  aria-pressed={format === item}
                  onClick={() => setFormat(item)}
                  className="focus-ring h-11 rounded-md px-2 text-sm text-muted-foreground aria-pressed:font-medium aria-pressed:text-foreground"
                >
                  {item === "curl" ? "cURL" : "JSON body"}
                </button>
              ))}
            </div>
            <CopyButton
              text={output}
              disabled={!!problem}
              label="Copy request"
              className="btn btn-primary h-11 flex-auto sm:flex-none disabled:opacity-45"
            />
          </div>
          <pre
            tabIndex={0}
            aria-label="Request"
            className="max-h-[min(32rem,55vh)] max-sm:whitespace-pre-wrap max-sm:wrap-anywhere overflow-auto bg-surface-1 p-4 font-mono text-[0.8125rem] leading-relaxed"
          >
            {output}
          </pre>
        </div>
      </aside>
    </div>
  );
}
