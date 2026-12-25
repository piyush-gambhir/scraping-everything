import type { Metadata } from "next";
import Link from "next/link";

import { JobTable } from "@/components/dashboard/job-table";
import { PageHeader, SampleNotice } from "@/components/dashboard/page-parts";
import { SAMPLE_JOBS } from "@/lib/sample-data";

export const metadata: Metadata = { title: "Jobs" };

export default function JobsPage() {
  return (
    <>
      <PageHeader
        title="Jobs"
        description="Every extraction, newest first."
        action={
          <Link href="/scraping" className="btn btn-primary h-11">
            New request
          </Link>
        }
      />
      <SampleNotice />
      <JobTable jobs={SAMPLE_JOBS} />
    </>
  );
}
