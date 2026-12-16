import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { api, getToken, setToken, type CurrentUser } from "./api";

interface AuthCtx {
  user: CurrentUser | null;
  ready: boolean;
  login: (email: string, password: string) => Promise<{ requires_2fa?: boolean; challenge?: string }>;
  verifyOtp: (challenge: string, code: string) => Promise<void>;
  signup: (name: string, email: string, password: string, role: string) => Promise<void>;
  logout: () => void;
  refresh: () => Promise<void>;
}

const Ctx = createContext<AuthCtx>(null as unknown as AuthCtx);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<CurrentUser | null>(null);
  const [ready, setReady] = useState(false);

  async function refresh() {
    if (!getToken()) {
      setUser(null);
      return;
    }
    try {
      const me = await api.get<CurrentUser>("/api/me");
      setUser(me);
    } catch {
      setToken(null);
      setUser(null);
    }
  }

  useEffect(() => {
    refresh().finally(() => setReady(true));
  }, []);

  async function login(email: string, password: string) {
    const res = await api.post<{ user?: CurrentUser; token?: string; requires_2fa?: boolean; challenge?: string }>(
      "/api/auth/login",
      { email, password }
    );
    if (res.requires_2fa && res.challenge) return res;
    setToken(res.token ?? null);
    setUser(res.user ?? null);
    return res;
  }

  async function verifyOtp(challenge: string, code: string) {
    const res = await api.post<{ user: CurrentUser; token: string }>("/api/auth/otp/verify", { challenge, code });
    setToken(res.token);
    setUser(res.user);
  }

  async function signup(name: string, email: string, password: string, role: string) {
    const res = await api.post<{ user: CurrentUser; token: string }>("/api/auth/signup", { name, email, password, role });
    setToken(res.token);
    setUser(res.user);
  }

  function logout() {
    setToken(null);
    setUser(null);
  }

  return <Ctx.Provider value={{ user, ready, login, verifyOtp, signup, logout, refresh }}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthCtx {
  return useContext(Ctx);
}
