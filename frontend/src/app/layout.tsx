import "./fonts.css";
import "./globals.css";
import { connection } from "next/server";
import Shell from "@/components/Shell";

export const metadata = { title: "Case Management", description: "Low-code case management" };

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  await connection(); // every answer has its own nonce, so no page is made in advance
  return (
    <html lang="en" suppressHydrationWarning>
      <body><Shell>{children}</Shell></body>
    </html>
  );
}
