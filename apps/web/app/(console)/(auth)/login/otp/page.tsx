import type { Metadata } from "next";

import { AuthForm } from "@/components/auth/auth-form";

export const metadata: Metadata = { title: "Log in with a code" };

export default function LoginCodePage() {
  return <AuthForm title="Log in with a code" flow="login" method="otp" />;
}
