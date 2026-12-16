import type { ReactNode } from "react";
import "./globals.css";

export const metadata = {
  title: "Agent Platform",
  description: "Internal coding-agent sessions",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-stone-50 text-stone-900 antialiased">
        <header className="border-b border-stone-200 bg-white">
          <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-6 py-4">
            <a href="/sessions" className="text-lg font-semibold tracking-tight">
              Agent Platform
            </a>
            <nav className="flex flex-wrap gap-4 text-sm text-stone-600">
              <a href="/sessions">Sessions</a>
              <a href="/approvals">Approvals</a>
              <a href="/usecases">Use cases</a>
              <a href="/integrations">Integrations</a>
              <a href="/kpi">KPI</a>
            </nav>
          </div>
        </header>
        <main className="mx-auto max-w-5xl px-6 py-8">{children}</main>
      </body>
    </html>
  );
}
