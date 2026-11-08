import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import localFont from "next/font/local";
import type { ReactNode } from "react";
import { SiteHeader } from "@/components/layout/site-header";
import { AppProviders } from "./providers";
import "./site.css";

const geist = localFont({
  src: "./fonts/geist-latin.woff2",
  variable: "--font-geist",
  weight: "100 900",
  display: "swap",
});

export const metadata: Metadata = {
  title: "GitDaily",
  description: "每日开源精选。",
};

export const viewport: Viewport = { themeColor: "#fbfbfd" };

// Run before hydration so the saved dark theme does not flash white.
const themeScript = `try{document.documentElement.dataset.theme=localStorage.getItem('gitdaily-theme')==='dark'?'dark':'light';}catch{document.documentElement.dataset.theme='light';}`;

export default async function RootLayout({ children }: { children: ReactNode }) {
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  return (
    <html lang="zh-CN" className={geist.variable} suppressHydrationWarning>
      <head><script nonce={nonce} dangerouslySetInnerHTML={{ __html: themeScript }} /></head>
      <body><AppProviders><SiteHeader />{children}</AppProviders></body>
    </html>
  );
}
