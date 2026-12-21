import type {
  AnalyzeDeckResponse,
  Card,
  CardDetailResponse,
  CardSearchResult,
  HealthResponse,
  PreconDetail,
  PreconEvaluation,
  PricingMode,
  Watchlist,
  WatchlistItem,
} from './types';

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number
  ) {
    super(message);
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
    ...init,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(data?.error || `HTTP ${res.status}`, res.status);
  }
  return data as T;
}

export const api = {
  health: () => request<HealthResponse>('/api/v1/health'),

  searchCards: async (q: string): Promise<CardSearchResult[]> => {
    const res = await request<{ results: CardSearchResult[] }>(
      `/api/v1/cards/search?q=${encodeURIComponent(q)}&limit=10`
    );
    return res.results || [];
  },

  getCardDetail: (oracleId: string) =>
    request<CardDetailResponse>(`/api/v1/cards/${encodeURIComponent(oracleId)}`),

  listDips: async (
    minPrice = 2.0,
    maxDrop = -15.0,
    limit = 30,
    view: 'established' | 'recent' = 'established'
  ): Promise<Card[]> => {
    const res = await request<{ items: Card[] }>(
      `/api/v1/market/dips?min_price=${minPrice}&max_drop=${maxDrop}&limit=${limit}&view=${view}`
    );
    return res.items || [];
  },

  analyzeDeck: (decklist: string, pricingMode: PricingMode) =>
    request<AnalyzeDeckResponse>('/api/v1/decks/analyze', {
      method: 'POST',
      body: JSON.stringify({ decklist, pricing_mode: pricingMode }),
    }),

  listPrecons: async (): Promise<PreconEvaluation[]> => {
    const res = await request<{ items: PreconEvaluation[] }>('/api/v1/precons');
    return res.items || [];
  },

  getPrecon: (id: string) =>
    request<PreconDetail>(`/api/v1/precons/${encodeURIComponent(id)}`),

  evaluatePrecon: (payload: { name: string; sealed_price_eur: number; decklist: string }) =>
    request<PreconEvaluation>('/api/v1/precons/evaluate', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getSession: () => request<{ connected: boolean }>('/api/v1/session'),

  connect: (code: string) =>
    request<{ connected: boolean }>('/api/v1/session', {
      method: 'POST',
      body: JSON.stringify({ code }),
    }),

  disconnect: () => request<void>('/api/v1/session', { method: 'DELETE' }),

  eraseMyData: () => request<{ ok: boolean }>('/api/v1/privacy/erase', { method: 'DELETE' }),

  listAlerts: async (): Promise<Watchlist[]> => {
    const res = await request<{ items: Watchlist[] | null }>('/api/v1/alerts');
    return res.items || [];
  },

  createAlert: (payload: {
    type: 'card' | 'deck';
    name: string;
    target_price_eur: number;
    items: WatchlistItem[];
  }) =>
    request<Watchlist>('/api/v1/alerts', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  deleteAlert: (id: string) =>
    request<void>(`/api/v1/alerts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
};

export function formatEUR(v: number | undefined | null): string {
  const n = typeof v === 'number' && Number.isFinite(v) ? v : 0;
  return `€${n.toFixed(2)}`;
}
