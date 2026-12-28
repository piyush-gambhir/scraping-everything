import type { ReactNode } from "react";

import { SiteProvider } from "@/components/provider";

export default function HomeLayout({ children }: { children: ReactNode }) {
  return <SiteProvider>{children}</SiteProvider>;
}
