"use client";

import { useSyncExternalStore } from "react";

import type { ExtractionSchema } from "@/lib/schemas";

const CHANGED = "scraping-everything:storage";

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    return "Could not save changes. Check browser storage space and permissions.";
  }
  window.dispatchEvent(new Event(CHANGED));
}

function subscribe(onChange: () => void) {
  window.addEventListener(CHANGED, onChange);
  window.addEventListener("storage", onChange);
  return () => {
    window.removeEventListener(CHANGED, onChange);
    window.removeEventListener("storage", onChange);
  };
}

function useStored(key: string, fallback: string): string {
  return useSyncExternalStore(
    subscribe,
    () => read(key) ?? fallback,
    () => fallback,
  );
}

const SCHEMAS = "scraping-everything:schemas";
const API_URL = "scraping-everything:api-url";
export const DEFAULT_API_URL = "http://localhost:8000";

export function useApiUrl() {
  return useStored(API_URL, DEFAULT_API_URL);
}

export function saveApiUrl(url: string) {
  return write(API_URL, url.trim().replace(/\/+$/, "") || DEFAULT_API_URL);
}

function parseSchemas(raw: string): ExtractionSchema[] {
  try {
    const value: unknown = JSON.parse(raw);
    return Array.isArray(value) ? (value as ExtractionSchema[]) : [];
  } catch {
    return [];
  }
}

export function useSavedSchemas(): ExtractionSchema[] {
  return parseSchemas(useStored(SCHEMAS, "[]"));
}

export function saveSchema(schema: ExtractionSchema, previousName?: string) {
  const saved = parseSchemas(read(SCHEMAS) ?? "[]");
  if (schema.name !== previousName && saved.some(({ name }) => name === schema.name)) {
    return "A saved schema already uses that name.";
  }
  const others = saved.filter(({ name }) => name !== previousName);
  return write(SCHEMAS, JSON.stringify([...others, schema]));
}

export function deleteSchema(name: string) {
  const rest = parseSchemas(read(SCHEMAS) ?? "[]").filter(
    (schema) => schema.name !== name,
  );
  return write(SCHEMAS, JSON.stringify(rest));
}
