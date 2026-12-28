import type { Metadata } from "next";

import { SchemaEditor } from "@/components/dashboard/schema-editor";

export const metadata: Metadata = { title: "New schema" };

export default function NewSchemaPage() {
  return <SchemaEditor />;
}
