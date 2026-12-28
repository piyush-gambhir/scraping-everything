import Link from "next/link";

import { Progress, Status } from "@/components/dashboard/page-parts";
import type { SampleJob } from "@/lib/sample-data";

export function JobTable({ jobs }: { jobs: SampleJob[] }) {
  return (
    <div className="panel overflow-x-auto">
      <table className="job-list data-table min-w-[44rem]">
        <thead>
          <tr>
            <th>Job</th>
            <th>Status</th>
            <th>Pages</th>
            <th className="text-right">Cost</th>
            <th>Created</th>
          </tr>
        </thead>
        <tbody>
          {jobs.map((job) => {
            const done = job.completed_urls + job.failed_urls;
            return (
              <tr key={job.id} className="relative hover:bg-surface-1">
                <td>
                  <Link
                    href={`/jobs/${job.id}`}
                    className="font-medium after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring"
                  >
                    {job.name}
                  </Link>
                  <span className="mt-0.5 block font-mono text-[0.8125rem] text-muted-foreground">
                    {job.schema}
                  </span>
                </td>
                <td>
                  <Status status={job.status} />
                </td>
                <td className="w-44">
                  <span className="tabular-nums">
                    {done} of {job.total_urls}
                  </span>
                  <div className="mt-2">
                    <Progress
                      value={Math.round((done / job.total_urls) * 100)}
                      label={`${job.name} progress`}
                      failed={job.status === "failed"}
                    />
                  </div>
                </td>
                <td className="text-right tabular-nums">
                  ${job.total_cost.toFixed(4)}
                </td>
                <td className="whitespace-nowrap text-muted-foreground">
                  {job.created_at}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
