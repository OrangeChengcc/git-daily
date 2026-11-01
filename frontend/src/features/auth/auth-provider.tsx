"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import type { components } from "@/lib/api/generated";

type AuthResponse = components["schemas"]["AuthResponse"];
type AuthState = AuthResponse & {
  loading: boolean;
  busy: boolean;
  error: string;
  refresh: () => Promise<void>;
  logout: () => Promise<void>;
};

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [auth, setAuth] = useState<AuthResponse>({ user: null, loginEnabled: false });
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const revision = useRef(0);

  const refresh = useCallback(async () => {
    const request = ++revision.current;
    try {
      const response = await fetch("/api/auth/me", { cache: "no-store", signal: AbortSignal.timeout(8000) });
      if (!response.ok) throw new Error("Authentication unavailable");
      const data: AuthResponse = await response.json();
      if (typeof data.loginEnabled !== "boolean" || (data.user !== null &&
          (!data.user || typeof data.user.id !== "string" || typeof data.user.githubLogin !== "string" ||
            !Number.isSafeInteger(data.user.registrationNumber) || data.user.registrationNumber < 1))) {
        throw new Error("Invalid authentication response");
      }
      if (request === revision.current) {
        setAuth(data);
        setError("");
      }
    } catch {
      if (request === revision.current) setError("登录状态获取失败，请重试。");
    } finally {
      if (request === revision.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
    const onFocus = () => { void refresh(); };
    window.addEventListener("focus", onFocus);
    return () => {
      ++revision.current;
      window.removeEventListener("focus", onFocus);
    };
  }, [refresh]);

  const logout = useCallback(async () => {
    ++revision.current;
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/auth/logout", { method: "POST", signal: AbortSignal.timeout(8000) });
      if (!response.ok) throw new Error("Logout failed");
      setAuth((current) => ({ ...current, user: null }));
    } catch {
      setError("退出失败，请重试。");
    } finally {
      setBusy(false);
    }
  }, []);

  return <AuthContext.Provider value={{ ...auth, loading, busy, error, refresh, logout }}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error("useAuth requires AuthProvider");
  return auth;
}
