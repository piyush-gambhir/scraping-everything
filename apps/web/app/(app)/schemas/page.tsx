import type { Metadata } from "next";
import Link from "next/link";

import { PageHeader } from "@/components/dashboard/page-parts";
import { SchemaList } from "@/components/dashboard/schema-list";

export const metadata: Metadata = { title: "Schemas" };

export default function SchemasPage() {
  return (
    <>
      <PageHeader
        title="Schemas"
        description="A schema lists the fields to find on a page. Your own schemas are saved in this browser."
        action={
          <Link href="/schemas/new" className="btn btn-primary h-11">
            New schema
          </Link>
        }
      />
      <SchemaList />
    </>
  );
}
