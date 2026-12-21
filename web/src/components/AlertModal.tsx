import { useEffect, useState } from 'react';
import { Bell, CheckCircle2, ExternalLink, Link2, Send, Trash2, X } from 'lucide-react';
import { ApiError, api, formatEUR } from '../api';
import { extractCode } from '../session';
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
  connected: boolean;
  linkError?: string;
  botUsername?: string;
  onConnectedChange: (connected: boolean) => void;
  onClose: () => void;
}

export default function AlertModal({
  open,
  draft,
  connected,
  linkError,
  botUsername,
  onConnectedChange,
  onClose,
}: AlertModalProps) {
  const [code, setCode] = useState('');
  const [connecting, setConnecting] = useState(false);
  const [accountError, setAccountError] = useState('');
  const [confirmErase, setConfirmErase] = useState(false);
  const [name, setName] = useState('');
  const [targetPrice, setTargetPrice] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [createdOk, setCreatedOk] = useState(false);
  const [activeAlerts, setActiveAlerts] = useState<Watchlist[]>([]);
  const [loadingList, setLoadingList] = useState(false);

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
    if (!connected) {
      setActiveAlerts([]);
      return;
    }
    if (!open) return;
    setLoadingList(true);
    api
      .listAlerts()
      .then(setActiveAlerts)
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) onConnectedChange(false);
        else setAccountError('Could not load your alerts. Please try again.');
      })
      .finally(() => setLoadingList(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, connected, createdOk]);

  useEffect(() => {
    if (!open) {
      setAccountError('');
      setConfirmErase(false);
    }
  }, [open]);

  if (!open) return null;

  const applyPreset = (pctOff: number) => {
    if (!draft) return;
    const val = Math.max(0.1, Number((draft.currentPrice * (1 - pctOff)).toFixed(2)));
    setTargetPrice(String(val));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draft) return;
    const numericTarget = Number.parseFloat(targetPrice);
    if (!Number.isFinite(numericTarget) || numericTarget <= 0) {
      setError('Inserisci un prezzo target in Euro valido (> 0).');
      return;
    }

    setSubmitting(true);
    setError('');
    try {
      await api.createAlert({
        type: draft.type,
        name: name.trim() || draft.name,
        target_price_eur: numericTarget,
        items: draft.items,
      });
      setCreatedOk(true);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onConnectedChange(false);
      setError(err instanceof Error ? err.message : 'Creazione alert fallita');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteAlert(id);
      setActiveAlerts((prev) => prev.filter((a) => a.id !== id));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onConnectedChange(false);
      else setAccountError('Could not delete the alert. Please try again.');
    }
  };

  const handleConnect = async (e: React.FormEvent) => {
    e.preventDefault();
    setConnecting(true);
    setAccountError('');
    try {
      await api.connect(extractCode(code));
      setCode('');
      setError('');
      onConnectedChange(true);
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : 'Connection failed');
    } finally {
      setConnecting(false);
    }
  };

  const runAccountAction = async (action: () => Promise<unknown>) => {
    setAccountError('');
    try {
      await action();
      setConfirmErase(false);
      setCreatedOk(false);
      onConnectedChange(false);
    } catch {
      setAccountError('Something went wrong. Please try again.');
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

        {!connected && (
          <form
            onSubmit={handleConnect}
            className="mt-5 space-y-3 rounded-xl border border-sky-500/30 bg-sky-500/5 p-4"
          >
            <h3 className="text-sm font-semibold text-zinc-100">Connect Telegram</h3>
            <p className="text-xs text-zinc-400">
              Send /start to the bot, then open the link it sends you or paste the code here. The
              code works once and expires after 10 minutes.
            </p>
            {botUsername && (
              <a
                href={`https://t.me/${botUsername}?start=connect`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-xs font-semibold text-sky-400 hover:text-sky-300"
              >
                Open @{botUsername}
                <ExternalLink className="h-3 w-3" />
              </a>
            )}
            <div className="flex gap-2">
              <input
                type="text"
                value={code}
                onChange={(e) => setCode(e.target.value)}
                placeholder="Paste code or link"
                aria-label="Telegram connection code"
                autoComplete="off"
                className="min-w-0 flex-1 rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-2 font-mono text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
                required
              />
              <button
                type="submit"
                disabled={connecting}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-bold text-zinc-950 hover:bg-sky-400 disabled:opacity-50"
              >
                <Link2 className="h-3.5 w-3.5" />
                {connecting ? 'Connecting...' : 'Connect'}
              </button>
            </div>
          </form>
        )}

        {(accountError || linkError) && (
          <div
            role="alert"
            className="mt-3 rounded-xl border border-rose-500/30 bg-rose-950/40 px-3 py-2 text-xs text-rose-300"
          >
            {accountError || linkError}
          </div>
        )}

        {draft && connected && (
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
              Your Active Alerts
            </h3>
          </div>

          {loadingList ? (
            <p className="text-xs text-zinc-500">Loading active watches...</p>
          ) : activeAlerts.length === 0 ? (
            <p className="rounded-xl border border-zinc-800/70 bg-zinc-900/30 p-3 text-xs text-zinc-500">
              {connected
                ? 'No active alerts yet.'
                : 'Connect Telegram to create, view or remove your price alerts.'}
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
                    {al.missing_cards && al.missing_cards.length > 0 ? (
                      <div className="mt-1 text-xs text-amber-300">
                        Paused: no current price for {al.missing_cards.slice(0, 2).join(', ')}
                        {al.missing_cards.length > 2 ? ` +${al.missing_cards.length - 2}` : ''}
                      </div>
                    ) : al.last_alerted_price_eur ? (
                      <div className="mt-1 text-xs text-zinc-500">
                        Alert sent at {formatEUR(al.last_alerted_price_eur)}. Next one if it drops
                        another 10%.
                      </div>
                    ) : null}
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

          {connected && (
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-zinc-800/80 pt-3 text-xs text-zinc-400">
              <a href="/api/v1/privacy/export" className="hover:text-zinc-100">
                Download my data
              </a>
              <button
                type="button"
                onClick={() => runAccountAction(api.disconnect)}
                className="hover:text-zinc-100"
              >
                Disconnect
              </button>
              {confirmErase ? (
                <span className="flex items-center gap-2 text-rose-300">
                  Delete all your alerts?
                  <button
                    type="button"
                    onClick={() => runAccountAction(api.eraseMyData)}
                    className="font-bold hover:text-rose-200"
                  >
                    Yes, delete
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmErase(false)}
                    className="text-zinc-400 hover:text-zinc-100"
                  >
                    Cancel
                  </button>
                </span>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmErase(true)}
                  className="hover:text-rose-300"
                >
                  Delete all my data
                </button>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
