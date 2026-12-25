import type { Metadata } from "next";
import { Suspense } from "react";

import { SavedSchemaEditor } from "@/components/dashboard/schema-editor";

export const metadata: Metadata = { title: "Schema" };

export default function SavedSchemaPage() {
  return (
    <Suspense>
      <SavedSchemaEditor />
    </Suspense>
  );
}
