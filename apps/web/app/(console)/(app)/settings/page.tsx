import type { Metadata } from "next";

import { PageHeader } from "@/components/dashboard/page-parts";
import { SettingsForm } from "@/components/dashboard/settings-form";

export const metadata: Metadata = { title: "Settings" };

export default function SettingsPage() {
  return (
    <>
      <PageHeader title="Settings" />
      <SettingsForm />
    </>
  );
}
