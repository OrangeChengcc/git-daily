import type { Metadata, Viewport } from "next";
import localFont from "next/font/local";
import type { ReactNode } from "react";
import { AuthProvider } from "@/features/auth/auth-provider";
import { FavoritesProvider } from "@/features/favorites/favorites-provider";
import { RecommendationsProvider } from "@/features/recommendations/recommendations-provider";
import { StatisticsProvider } from "@/features/statistics/statistics-provider";
import { RepositoryProvider } from "@/features/site-repository/repository-provider";
import { RepositoryStarProvider } from "@/features/site-repository/star-provider";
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

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="zh-CN" className={geist.variable} suppressHydrationWarning>
      <head><script dangerouslySetInnerHTML={{ __html: themeScript }} /></head>
      <body><RepositoryProvider><StatisticsProvider><AuthProvider><RepositoryStarProvider><FavoritesProvider><RecommendationsProvider>{children}</RecommendationsProvider></FavoritesProvider></RepositoryStarProvider></AuthProvider></StatisticsProvider></RepositoryProvider></body>
    </html>
  );
}
