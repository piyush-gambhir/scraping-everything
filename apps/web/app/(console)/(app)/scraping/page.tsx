import type { Metadata } from "next";

import { PageHeader } from "@/components/dashboard/page-parts";
import { RequestBuilder } from "@/components/dashboard/request-builder";

export const metadata: Metadata = { title: "New request" };

export default function NewRequestPage() {
  return (
    <>
      <PageHeader
        title="New request"
        description="Choose the pages and the fields, then copy the finished request and run it against your API."
      />
      <RequestBuilder />
    </>
  );
}
