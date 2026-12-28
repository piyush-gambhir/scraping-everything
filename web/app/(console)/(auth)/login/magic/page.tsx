import type { Metadata } from "next";

import { AuthForm } from "@/components/auth/auth-form";

export const metadata: Metadata = { title: "Log in with a link" };

export default function LoginLinkPage() {
  return <AuthForm title="Log in with a link" flow="login" method="magic" />;
}
