"use client";

import type { ReactNode } from "react";
import { AuthProvider } from "@/features/auth/auth-provider";
import { FavoritesProvider } from "@/features/favorites/favorites-provider";
import { StatisticsProvider } from "@/features/statistics/statistics-provider";

export function AppProviders({ children }: { children: ReactNode }) {
  return <StatisticsProvider>
    <AuthProvider>
      <FavoritesProvider>{children}</FavoritesProvider>
    </AuthProvider>
  </StatisticsProvider>;
}
