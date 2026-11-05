"use client";

import type { ReactNode } from "react";
import { AuthProvider } from "@/features/auth/auth-provider";
import { FavoritesProvider } from "@/features/favorites/favorites-provider";
import { StatisticsProvider } from "@/features/statistics/statistics-provider";
import { RepositoryProvider } from "@/features/site-repository/repository-provider";
import { RepositoryStarProvider } from "@/features/site-repository/star-provider";

export function AppProviders({ children }: { children: ReactNode }) {
  return <RepositoryProvider>
    <StatisticsProvider>
      <AuthProvider>
        <RepositoryStarProvider>
          <FavoritesProvider>{children}</FavoritesProvider>
        </RepositoryStarProvider>
      </AuthProvider>
    </StatisticsProvider>
  </RepositoryProvider>;
}
