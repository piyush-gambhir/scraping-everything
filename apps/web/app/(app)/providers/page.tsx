import { BrandIcon } from "@/components/brand-icon";
import type { Metadata } from "next";
import Link from "next/link";

import { PageHeader } from "@/components/dashboard/page-parts";
import { PROVIDERS } from "@/lib/providers";

export const metadata: Metadata = { title: "Providers" };

export default function ProvidersPage() {
  return (
    <>
      <PageHeader
        title="Providers"
        description="Add a key to the API's .env file and restart it. Keys are never entered here."
        action={
          <Link href="/docs/providers" className="btn btn-secondary h-11">
            Provider guide
          </Link>
        }
      />
      <div className="panel overflow-x-auto provider-list">
        <table className="data-table min-w-[36rem]">
          <thead>
            <tr>
              <th>Provider</th>
              <th>Name in requests</th>
              <th>Environment variable</th>
            </tr>
          </thead>
          <tbody>
            {PROVIDERS.map((provider) => (
              <tr key={provider.id}>
                <td className="font-medium">
                  <BrandIcon name={provider.id} size={21} /> {provider.name}
                </td>
                <td className="font-mono text-[0.8125rem]">{provider.id}</td>
                <td className="font-mono text-[0.8125rem]">
                  {provider.env.map((name) => (
                    <span key={name} className="block">
                      {name}
                    </span>
                  ))}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
