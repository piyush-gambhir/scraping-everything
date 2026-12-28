import Link from "next/link";

import AuthLayout from "./(auth)/layout";

/** For a job or page the dashboard does not have. Other addresses get the website's 404. */
export default function NotFound() {
  return (
    <AuthLayout>
      <h1>This page does not exist</h1>
      <p className="mt-3 text-muted-foreground">
        The address may have changed.
      </p>
      <Link href="/jobs" className="btn btn-primary mt-7">
        Go to jobs
      </Link>
    </AuthLayout>
  );
}
