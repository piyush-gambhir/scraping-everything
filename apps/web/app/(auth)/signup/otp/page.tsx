import type { Metadata } from "next";

import { AuthForm } from "@/components/auth/auth-form";

export const metadata: Metadata = { title: "Sign up with a code" };

export default function SignupCodePage() {
  return <AuthForm title="Sign up with a code" flow="signup" method="otp" />;
}
