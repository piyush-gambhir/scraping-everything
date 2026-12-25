import type { Metadata } from "next";

import { SchemaEditor } from "@/components/dashboard/schema-editor";

export const metadata: Metadata = { title: "Schema" };

export default async function SchemaPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <SchemaEditor name={decodeURIComponent(id)} />;
}
