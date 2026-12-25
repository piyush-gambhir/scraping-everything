import type { Metadata } from "next";

import { AuthForm } from "@/components/auth/auth-form";

export const metadata: Metadata = { title: "Sign up with a link" };

export default function SignupLinkPage() {
  return <AuthForm title="Sign up with a link" flow="signup" method="magic" />;
}
