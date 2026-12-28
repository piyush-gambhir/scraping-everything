import type { Metadata } from "next";

import { PageHeader, SampleNotice } from "@/components/dashboard/page-parts";
import { SAMPLE_USAGE } from "@/lib/sample-data";

export const metadata: Metadata = { title: "Usage" };

export default function UsagePage() {
  const total = SAMPLE_USAGE.reduce((sum, row) => sum + row.cost, 0);
  const highest = Math.max(...SAMPLE_USAGE.map((row) => row.cost));
  return (
    <>
      <PageHeader
        title="Usage"
        description="Estimated model cost by provider. Your provider's bill has the exact amounts."
      />
      <SampleNotice />
      <p className="text-muted-foreground">Estimated cost this month</p>
      <p className="mt-1 text-5xl font-semibold tracking-[-0.035em]">
        ${total.toFixed(2)}
      </p>
      <div className="panel relative mt-8 overflow-x-auto">
        <table className="data-table min-w-[42rem]">
          <thead>
            <tr>
              <th>Provider</th>
              <th className="text-right">Requests</th>
              <th className="text-right">Tokens</th>
              <th className="text-right">Cost</th>
              <th className="w-1/3">
                <span className="sr-only">Share of cost</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {SAMPLE_USAGE.map((row) => (
              <tr key={row.provider}>
                <td className="font-medium">{row.provider}</td>
                <td className="text-right tabular-nums">
                  {row.requests.toLocaleString("en-US")}
                </td>
                <td className="text-right tabular-nums">
                  {row.tokens.toLocaleString("en-US")}
                </td>
                <td className="text-right tabular-nums">
                  ${row.cost.toFixed(2)}
                </td>
                <td aria-hidden>
                  <span
                    className="block h-3 rounded-[3px] bg-brand"
                    style={{ width: `${(row.cost / highest) * 100}%` }}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
