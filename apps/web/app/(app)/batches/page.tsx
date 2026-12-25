import type { Metadata } from "next";
import Link from "next/link";

import { JobTable } from "@/components/dashboard/job-table";
import { PageHeader, SampleNotice } from "@/components/dashboard/page-parts";
import { SAMPLE_JOBS } from "@/lib/sample-data";

export const metadata: Metadata = { title: "Batches" };

export default function BatchesPage() {
  return (
    <>
      <PageHeader
        title="Batches"
        description="Jobs with more than one page. They run in the background."
        action={
          <Link href="/docs/batch-jobs" className="btn btn-secondary h-11">
            Batch job guide
          </Link>
        }
      />
      <SampleNotice />
      <JobTable jobs={SAMPLE_JOBS.filter((job) => job.total_urls > 1)} />
    </>
  );
}
