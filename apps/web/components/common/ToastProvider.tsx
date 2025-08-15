"use client";

import React, { createContext, useContext, useMemo, useState } from "react";

type Toast = { id: string; title: string; description?: string };
type ToastContextValue = {
  show: (title: string, description?: string) => void;
};

const ToastContext = createContext<ToastContextValue | undefined>(undefined);

export function ToastProvider({
  children,
}: {
  readonly children: React.ReactNode;
}) {
  const [toasts, setToasts] = useState<Toast[]>([]);

  const show = (title: string, description?: string) => {
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    setToasts((prev) => [...prev, { id, title, description }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 2500);
  };

  const value = useMemo<ToastContextValue>(() => ({ show }), []);

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="fixed bottom-4 right-4 z-50 space-y-2">
        {toasts.map((t) => (
          <div
            key={t.id}
            className="min-w-64 max-w-sm rounded-md border border-neutral-800 bg-neutral-950 px-4 py-3 shadow-xl"
          >
            <div className="text-sm text-white">{t.title}</div>
            {t.description ? (
              <div className="mt-0.5 text-xs text-neutral-400">
                {t.description}
              </div>
            ) : null}
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error("useToast must be used within ToastProvider");
  return ctx;
}
