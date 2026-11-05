"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { getAuth, logoutSession, type AuthResponse } from "./api";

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
      const data = await getAuth();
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
      await logoutSession();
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
