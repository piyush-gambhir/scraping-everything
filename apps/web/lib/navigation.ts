import {
  Activity,
  Boxes,
  ChartColumn,
  FileJson,
  Layers,
  ListChecks,
  Plus,
  ScrollText,
  Settings,
  Webhook,
} from "lucide-react";

export const GROUPS = [
  {
    label: "Extract",
    items: [
      { label: "New request", href: "/scraping", icon: Plus },
      { label: "Jobs", href: "/jobs", icon: ListChecks },
      { label: "Batches", href: "/batches", icon: Layers },
      { label: "Schemas", href: "/schemas", icon: FileJson },
    ],
  },
  {
    label: "Manage",
    items: [
      { label: "Providers", href: "/providers", icon: Boxes },
      { label: "Webhooks", href: "/webhooks", icon: Webhook },
      { label: "Usage", href: "/billing", icon: ChartColumn },
      { label: "Audit log", href: "/audit", icon: ScrollText },
      { label: "Status", href: "/status", icon: Activity },
      { label: "Settings", href: "/settings", icon: Settings },
    ],
  },
];
