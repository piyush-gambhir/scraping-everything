"use client";

import { useState, type FormEvent } from "react";

import { saveApiUrl, useApiUrl } from "@/lib/storage";

export function SettingsForm() {
  const apiUrl = useApiUrl();
  const [status, setStatus] = useState("");

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const value = new FormData(event.currentTarget).get("api-url");
    setStatus(saveApiUrl(String(value ?? "")) ?? "Saved");
  };

  return (
    <form onSubmit={onSubmit} className="panel max-w-2xl p-5 sm:p-6">
      <label htmlFor="api-url" className="field-label">
        API address
      </label>
      <input
        key={apiUrl}
        id="api-url"
        name="api-url"
        type="url"
        required
        defaultValue={apiUrl}
        onChange={() => setStatus("")}
        className="field"
      />
      <p className="mt-2 text-sm text-muted-foreground">
        Used in the requests you copy. It is saved in this browser only.
      </p>
      <div className="mt-6 flex items-center gap-4">
        <button type="submit" className="btn btn-primary h-10">
          Save
        </button>
        <span role="status" className={status === "Saved" ? "text-sm text-success" : "text-sm text-destructive"}>
          {status}
        </span>
      </div>
    </form>
  );
}
