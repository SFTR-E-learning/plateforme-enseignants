// Client API minimal: meme origine que le serveur Go, donc chemin relatif.
const TOKEN_KEY = "plateforme_token";

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(t: string | null) {
  if (t) localStorage.setItem(TOKEN_KEY, t);
  else localStorage.removeItem(TOKEN_KEY);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  const tok = getToken();
  if (tok) headers["Authorization"] = "Bearer " + tok;
  let payload: BodyInit | undefined;
  if (body instanceof FormData) {
    payload = body; // le navigateur met le Content-Type multipart
  } else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }
  const res = await fetch(path, { method, headers, body: payload });
  let data: unknown = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }
  if (!res.ok) {
    const d = data as { error?: string } | null;
    throw new ApiError(res.status, d && d.error ? d.error : "Erreur " + res.status);
  }
  return data as T;
}

export const api = {
  get: <T>(p: string) => request<T>("GET", p),
  post: <T>(p: string, b?: unknown) => request<T>("POST", p, b ?? {}),
  put: <T>(p: string, b: unknown) => request<T>("PUT", p, b),
  del: <T>(p: string) => request<T>("DELETE", p),
};

// Telechargement avec en-tete Authorization, puis sauvegarde cote navigateur.
export async function downloadFile(fileId: string, name: string) {
  const tok = getToken();
  const res = await fetch("/api/files/" + fileId, {
    headers: tok ? { Authorization: "Bearer " + tok } : {},
  });
  if (!res.ok) throw new ApiError(res.status, "Telechargement impossible.");
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export interface CurrentUser {
  id: string;
  name: string;
  email: string;
  role: string;
  wilaya?: string;
  phone?: string;
  bio?: string;
  payout_info?: string;
  totp_enabled: boolean;
  created_at: string;
}

export interface Material {
  file_id: string;
  name: string;
  size: number;
  ext: string;
}

export interface QuizQuestion {
  id: string;
  prompt: string;
  choices: string[];
  answer?: number;
}

export interface Quiz {
  title: string;
  questions: QuizQuestion[];
}

export interface PlanView {
  id: string;
  author_id: string;
  author_name: string;
  title: string;
  subject: string;
  level: string;
  year: string;
  topic: string;
  objective: string;
  tags: string[];
  price: number;
  free_preview: string;
  status: string;
  rating_avg: number;
  rating_count: number;
  sales_count: number;
  materials: Material[];
  has_quiz: boolean;
  unlocked: boolean;
  content?: string;
  created_at: string;
  updated_at: string;
}

export interface PlanListResponse {
  items: PlanView[];
  total: number;
  page: number;
  page_size: number;
}

export interface OrderView {
  id: string;
  plan_id: string;
  plan_title: string;
  amount: number;
  commission: number;
  author_share: number;
  method: string;
  status: string;
  confirm_code?: string;
  created_at: string;
  paid_at?: string;
}

export interface LibraryEntry {
  plan: PlanView;
  order_id: string;
  materials: Material[];
  purchased_at: string;
}

export function fmtDA(n: number): string {
  return n.toLocaleString("fr-DZ").replace(/\u202f|\u00a0/g, " ") + " DA";
}

export function fmtDate(iso: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  return d.toLocaleDateString("fr-FR", { day: "2-digit", month: "short", year: "numeric" });
}
