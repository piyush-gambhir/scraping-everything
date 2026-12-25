import type { ReactNode } from "react";

import { CommandK } from "@/components/common/CommandK";
import { DashboardShell } from "@/components/dashboard/shell";

export default function DashboardLayout({ children }: { children: ReactNode }) {
  return (
    <DashboardShell>
      {children}
      <CommandK />
    </DashboardShell>
  );
}
