"use client";

import { type ReactNode, useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";

/** Plays the motion inside it once, when it scrolls into view. */
export function Scene({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const [state, setState] = useState("");

  useEffect(() => {
    const observer = new IntersectionObserver(
      ([entry]) => {
        setState(entry.isIntersecting ? "scene-play" : "scene-wait");
        if (entry.isIntersecting) observer.disconnect();
      },
      { threshold: 0.35 },
    );
    if (root.current) observer.observe(root.current);
    return () => observer.disconnect();
  }, []);

  return (
    <div ref={root} aria-hidden="true" className={cn(className, state)}>
      {children}
    </div>
  );
}
