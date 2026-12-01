import { useEffect, useState } from 'react';
import { Bell, CheckCircle2, ExternalLink, Send, Trash2, X } from 'lucide-react';
import { api, formatEUR } from '../api';
import type { Watchlist, WatchlistItem } from '../types';

export interface AlertDraft {
  type: 'card' | 'deck';
  name: string;
  currentPrice: number;
  items: WatchlistItem[];
}

interface AlertModalProps {
  open: boolean;
  draft: AlertDraft | null;
  savedChatId: string;
  botUsername?: string;
  onSaveChatId: (chatId: string) => void;
  onClose: () => void;
}

export default function AlertModal({
  open,
  draft,
  savedChatId,
  botUsername,
  onSaveChatId,
  onClose,
}: AlertModalProps) {
  const [chatId, setChatId] = useState(savedChatId);
  const [name, setName] = useState('');
  const [targetPrice, setTargetPrice] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [createdOk, setCreatedOk] = useState(false);
  const [activeAlerts, setActiveAlerts] = useState<Watchlist[]>([]);
  const [loadingList, setLoadingList] = useState(false);

  useEffect(() => {
    setChatId(savedChatId);
  }, [savedChatId]);

  useEffect(() => {
    if (draft) {
      setName(draft.name);
      const suggested = Math.max(0.5, Number((draft.currentPrice * 0.88).toFixed(2)));
      setTargetPrice(String(suggested));
      setCreatedOk(false);
      setError('');
    }
  }, [draft]);

  useEffect(() => {
    if (!open || !chatId.trim()) return;
    setLoadingList(true);
    api
      .listAlerts(chatId.trim())
      .then(setActiveAlerts)
      .catch(() => {})
      .finally(() => setLoadingList(false));
  }, [open, chatId, createdOk]);

  if (!open) return null;

  const applyPreset = (pctOff: number) => {
    if (!draft) return;
    const val = Math.max(0.1, Number((draft.currentPrice * (1 - pctOff)).toFixed(2)));
    setTargetPrice(String(val));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draft) return;
    const trimmedChat = chatId.trim();
    const numericTarget = Number.parseFloat(targetPrice);
    if (!trimmedChat) {
      setError('Inserisci il tuo Telegram Chat ID (invia /start al bot per ottenerlo).');
      return;
    }
    if (!Number.isFinite(numericTarget) || numericTarget <= 0) {
      setError('Inserisci un prezzo target in Euro valido (> 0).');
      return;
    }

    setSubmitting(true);
    setError('');
    try {
      await api.createAlert({
        telegram_chat_id: trimmedChat,
        type: draft.type,
        name: name.trim() || draft.name,
        target_price_eur: numericTarget,
        items: draft.items,
      });
      onSaveChatId(trimmedChat);
      setCreatedOk(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Creazione alert fallita');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteAlert(id);
      setActiveAlerts((prev) => prev.filter((a) => a.id !== id));
    } catch {
      // ignore
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        className="relative max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={onClose}
          className="absolute right-4 top-4 rounded-lg border border-zinc-800 bg-zinc-900 p-1.5 text-zinc-400 hover:text-zinc-100"
          aria-label="Close"
        >
          <X className="h-4 w-4" />
        </button>

        <div className="flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
            <Bell className="h-5 w-5" />
          </div>
          <div>
            <h2 className="text-lg font-bold text-zinc-100">Telegram Price Drop Alerts</h2>
            <p className="text-xs text-zinc-400">
              Instant push notification when Cardmarket EUR trend drops below target.
            </p>
          </div>
        </div>

        {draft && (
          <form onSubmit={handleSubmit} className="mt-5 space-y-4 border-b border-zinc-800/80 pb-5">
            <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-3.5">
              <div className="flex items-center justify-between text-xs text-zinc-400">
                <span className="uppercase tracking-wider">
                  {draft.type === 'deck' ? 'Monitored Decklist' : 'Monitored Card'}
                </span>
                <span>Current EUR: {formatEUR(draft.currentPrice)}</span>
              </div>
              <input
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="mt-1.5 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-sm font-semibold text-zinc-100 focus:border-emerald-500 focus:outline-none"
                placeholder="Deck or Card title"
              />
            </div>

            <div>
              <div className="flex items-center justify-between">
                <label className="block text-xs font-medium text-zinc-300">
                  Target Threshold (€ EUR)
                </label>
                <div className="flex gap-1.5">
                  {[0.1, 0.15, 0.25].map((pct) => (
                    <button
                      key={pct}
                      type="button"
                      onClick={() => applyPreset(pct)}
                      className="rounded-md border border-zinc-800 bg-zinc-900 px-2 py-0.5 font-mono text-[11px] text-emerald-400 hover:border-emerald-500/50"
                    >
                      -{Math.round(pct * 100)}%
                    </button>
                  ))}
                </div>
              </div>
              <input
                type="number"
                step="0.01"
                min="0.05"
                value={targetPrice}
                onChange={(e) => setTargetPrice(e.target.value)}
                className="mt-1.5 w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2 font-mono text-base text-zinc-100 focus:border-emerald-500 focus:outline-none"
                required
              />
            </div>

            <div>
              <div className="flex items-center justify-between">
                <label className="block text-xs font-medium text-zinc-300">Telegram Chat ID</label>
                {botUsername ? (
                  <a
                    href={`https://t.me/${botUsername}?start=connect`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1 text-xs text-sky-400 hover:text-sky-300"
                  >
                    Open @{botUsername} (/start)
                    <ExternalLink className="h-3 w-3" />
                  </a>
                ) : (
                  <span className="text-[11px] text-zinc-500">Send /start to the Telegram Bot</span>
                )}
              </div>
              <input
                type="text"
                value={chatId}
                onChange={(e) => {
                  setChatId(e.target.value);
                  onSaveChatId(e.target.value.trim());
                }}
                placeholder="e.g. 123456789"
                className="mt-1.5 w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2 font-mono text-sm text-zinc-100 focus:border-emerald-500 focus:outline-none"
                required
              />
            </div>

            {error && (
              <div className="rounded-xl border border-rose-500/30 bg-rose-950/40 px-3 py-2 text-xs text-rose-300">
                {error}
              </div>
            )}

            {createdOk ? (
              <div className="flex items-center gap-2 rounded-xl border border-emerald-500/30 bg-emerald-950/30 px-3.5 py-2.5 text-sm text-emerald-300">
                <CheckCircle2 className="h-4 w-4 shrink-0" />
                Alert attivo! Riceverai una notifica su Telegram appena scende sotto{' '}
                <strong className="font-mono">{formatEUR(Number(targetPrice))}</strong>.
              </div>
            ) : (
              <button
                type="submit"
                disabled={submitting}
                className="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 px-4 py-2.5 text-sm font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-50"
              >
                <Send className="h-4 w-4" />
                {submitting ? 'Saving Alert...' : 'Activate Telegram Alert'}
              </button>
            )}
          </form>
        )}

        <div className="mt-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
              Active Watches for Chat ID
            </h3>
            {!draft && (
              <input
                type="text"
                value={chatId}
                onChange={(e) => {
                  setChatId(e.target.value);
                  onSaveChatId(e.target.value.trim());
                }}
                placeholder="Paste Telegram Chat ID..."
                className="w-44 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1 font-mono text-xs text-zinc-200 focus:border-emerald-500 focus:outline-none"
              />
            )}
          </div>

          {loadingList ? (
            <p className="text-xs text-zinc-500">Loading active watches...</p>
          ) : activeAlerts.length === 0 ? (
            <p className="rounded-xl border border-zinc-800/70 bg-zinc-900/30 p-3 text-xs text-zinc-500">
              {chatId.trim()
                ? 'No active alerts for this Telegram Chat ID yet.'
                : 'Enter your Telegram Chat ID to view or remove your active price alerts.'}
            </p>
          ) : (
            <div className="space-y-2">
              {activeAlerts.map((al) => (
                <div
                  key={al.id}
                  className="flex items-center justify-between rounded-xl border border-zinc-800 bg-zinc-900/50 px-3.5 py-2.5 text-sm"
                >
                  <div className="min-w-0 pr-3">
                    <div className="flex items-center gap-2">
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-zinc-300">
                        {al.type}
                      </span>
                      <span className="truncate font-medium text-zinc-100">{al.name}</span>
                    </div>
                    <div className="mt-0.5 font-mono text-xs text-zinc-400 tabular-nums">
                      Now {formatEUR(al.last_known_price_eur)} · Target ≤{' '}
                      <span className="text-emerald-400">{formatEUR(al.target_price_eur)}</span>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => handleDelete(al.id)}
                    className="rounded-lg p-1.5 text-zinc-500 hover:bg-rose-950/50 hover:text-rose-400"
                    title="Delete alert"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
