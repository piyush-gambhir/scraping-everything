import type { Metadata } from "next";

import { SchemaEditor } from "@/components/dashboard/schema-editor";
import { TEMPLATES } from "@/lib/schemas";

export const metadata: Metadata = { title: "Schema" };

export function generateStaticParams() {
  return TEMPLATES.map(({ name }) => ({ id: name }));
}

export default async function SchemaPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <SchemaEditor name={decodeURIComponent(id)} />;
}
