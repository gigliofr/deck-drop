import { useEffect, useState } from 'react';
import { Bell, ExternalLink, RefreshCw, TrendingDown, X } from 'lucide-react';
import { api, formatEUR } from '../api';
import type { CardDetailResponse, WatchlistItem } from '../types';
import PriceChart from './PriceChart';

interface CardDetailModalProps {
  oracleId: string | null;
  onClose: () => void;
  onCreateAlert: (target: {
    type: 'card';
    name: string;
    currentPrice: number;
    items: WatchlistItem[];
  }) => void;
}

export default function CardDetailModal({
  oracleId,
  onClose,
  onCreateAlert,
}: CardDetailModalProps) {
  const [detail, setDetail] = useState<CardDetailResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [showBackFace, setShowBackFace] = useState(false);

  useEffect(() => {
    if (!oracleId) {
      setDetail(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError('');
    setShowBackFace(false);

    api
      .getCardDetail(oracleId)
      .then((res) => {
        if (!cancelled) setDetail(res);
      })
      .catch((err: Error) => {
        if (!cancelled) setError(err.message);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [oracleId]);

  useEffect(() => {
    if (!oracleId) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [oracleId, onClose]);

  if (!oracleId) return null;

  const primary = detail?.printings?.[0];
  const displayedImage =
    showBackFace && primary?.back_image_uri ? primary.back_image_uri : primary?.image_uri;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-3 backdrop-blur-sm sm:p-6"
      onClick={onClose}
    >
      <div
        className="relative max-h-[90vh] w-full max-w-4xl overflow-y-auto rounded-2xl border border-zinc-800 bg-zinc-950 p-5 shadow-2xl sm:p-6"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={onClose}
          className="absolute right-4 top-4 rounded-lg border border-zinc-800 bg-zinc-900 p-2 text-zinc-400 hover:border-zinc-700 hover:text-zinc-100"
          aria-label="Close modal"
        >
          <X className="h-4 w-4" />
        </button>

        {loading && (
          <div className="flex h-64 items-center justify-center gap-2 text-sm text-zinc-400">
            <RefreshCw className="h-4 w-4 animate-spin text-emerald-400" />
            Loading 90-day price history & editions...
          </div>
        )}

        {error && !loading && (
          <div className="rounded-xl border border-rose-500/30 bg-rose-950/30 p-4 text-sm text-rose-300">
            {error}
          </div>
        )}

        {detail && !loading && (
          <div className="space-y-6">
            <div className="flex flex-col gap-5 sm:flex-row">
              {displayedImage ? (
                <div className="relative mx-auto w-44 shrink-0 sm:mx-0">
                  <img
                    src={displayedImage}
                    alt={detail.name}
                    className="w-full rounded-xl border border-zinc-800 shadow-lg"
                  />
                  {primary?.back_image_uri && (
                    <button
                      type="button"
                      onClick={() => setShowBackFace((v) => !v)}
                      className="mt-2 flex w-full items-center justify-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-300 hover:border-zinc-700"
                    >
                      <RefreshCw className="h-3.5 w-3.5" />
                      Flip Face
                    </button>
                  )}
                </div>
              ) : null}

              <div className="flex-1 space-y-4">
                <div>
                  <h2 className="text-xl font-bold text-zinc-100 sm:text-2xl">{detail.name}</h2>
                  {detail.type_line && (
                    <p className="mt-0.5 text-sm text-zinc-400">
                      {detail.type_line} {detail.mana_cost ? `· ${detail.mana_cost}` : ''}
                    </p>
                  )}
                </div>

                <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                  <div className="rounded-xl border border-zinc-800/90 bg-zinc-900/60 p-3">
                    <div className="text-[11px] uppercase tracking-wider text-zinc-500">
                      Cheapest EUR
                    </div>
                    <div className="mt-1 font-mono text-lg font-bold text-emerald-400 tabular-nums">
                      {formatEUR(detail.cheapest_eur)}
                    </div>
                  </div>
                  <div className="rounded-xl border border-zinc-800/90 bg-zinc-900/60 p-3">
                    <div className="text-[11px] uppercase tracking-wider text-zinc-500">
                      30d Moving Avg
                    </div>
                    <div className="mt-1 font-mono text-lg font-semibold text-zinc-200 tabular-nums">
                      {formatEUR(detail.stats.avg_30d_eur)}
                    </div>
                  </div>
                  <div className="rounded-xl border border-zinc-800/90 bg-zinc-900/60 p-3">
                    <div className="text-[11px] uppercase tracking-wider text-zinc-500">
                      90d Low / High
                    </div>
                    <div className="mt-1 font-mono text-sm font-semibold text-zinc-300 tabular-nums">
                      {formatEUR(detail.stats.min_90d_eur)} – {formatEUR(detail.stats.max_90d_eur)}
                    </div>
                  </div>
                  <div className="rounded-xl border border-zinc-800/90 bg-zinc-900/60 p-3">
                    <div className="text-[11px] uppercase tracking-wider text-zinc-500">
                      7d Change
                    </div>
                    <div
                      className={`mt-1 flex items-center gap-1 font-mono text-lg font-bold tabular-nums ${
                        detail.stats.drop_pct_7d < 0
                          ? 'text-emerald-400'
                          : detail.stats.drop_pct_7d > 0
                            ? 'text-rose-400'
                            : 'text-zinc-400'
                      }`}
                    >
                      {detail.stats.drop_pct_7d < 0 && <TrendingDown className="h-4 w-4" />}
                      {detail.stats.drop_pct_7d > 0 ? '+' : ''}
                      {detail.stats.drop_pct_7d.toFixed(1)}%
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap gap-2.5 pt-1">
                  <button
                    type="button"
                    onClick={() =>
                      onCreateAlert({
                        type: 'card',
                        name: detail.name,
                        currentPrice: detail.cheapest_eur,
                        items: [{ oracle_id: detail.oracle_id, card_name: detail.name, quantity: 1 }],
                      })
                    }
                    className="inline-flex items-center gap-2 rounded-xl bg-emerald-500 px-4 py-2 text-sm font-semibold text-zinc-950 transition hover:bg-emerald-400"
                  >
                    <Bell className="h-4 w-4" />
                    Set Price Drop Alert
                  </button>
                  {primary?.cardmarket_uri && (
                    <a
                      href={primary.cardmarket_uri}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-2 rounded-xl border border-zinc-700 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:border-zinc-500"
                    >
                      Buy on Cardmarket
                      <ExternalLink className="h-3.5 w-3.5" />
                    </a>
                  )}
                </div>
              </div>
            </div>

            <div className="space-y-2">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
                90-Day EUR Market Trend (Cheapest Printing)
              </h3>
              <div className="rounded-xl border border-zinc-800/80 bg-zinc-900/30 p-3">
                <PriceChart
                  data={detail.price_history.map((p) => ({ date: p.date, value: p.eur }))}
                  avgLine={detail.stats.avg_30d_eur}
                  height={230}
                />
              </div>
            </div>

            <div className="space-y-2">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
                All Printings Ranked by EUR Price ({detail.printings.length})
              </h3>
              <div className="overflow-x-auto rounded-xl border border-zinc-800">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-zinc-800 bg-zinc-900/80 text-xs uppercase text-zinc-400">
                    <tr>
                      <th className="px-3.5 py-2.5">Edition</th>
                      <th className="px-3.5 py-2.5">Rarity</th>
                      <th className="px-3.5 py-2.5 text-right">EUR</th>
                      <th className="px-3.5 py-2.5 text-right">EUR Foil</th>
                      <th className="px-3.5 py-2.5 text-right">7d Trend</th>
                      <th className="px-3.5 py-2.5 text-right">Market</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-800/70">
                    {detail.printings.map((p, idx) => (
                      <tr key={p.scryfall_id} className="hover:bg-zinc-900/50">
                        <td className="px-3.5 py-2.5">
                          <div className="flex items-center gap-2">
                            <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-xs uppercase text-zinc-200">
                              {p.set_code} #{p.collector_number}
                            </span>
                            <span className="truncate text-zinc-300">{p.set_name}</span>
                            {idx === 0 && (
                              <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-400">
                                Cheapest
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-3.5 py-2.5 capitalize text-zinc-400">{p.rarity}</td>
                        <td className="px-3.5 py-2.5 text-right font-mono font-semibold text-zinc-100 tabular-nums">
                          {p.current_prices.eur > 0 ? formatEUR(p.current_prices.eur) : '—'}
                        </td>
                        <td className="px-3.5 py-2.5 text-right font-mono text-zinc-400 tabular-nums">
                          {p.current_prices.eur_foil ? formatEUR(p.current_prices.eur_foil) : '—'}
                        </td>
                        <td className="px-3.5 py-2.5 text-right font-mono text-xs tabular-nums">
                          <span
                            className={
                              p.stats.drop_pct_7d < 0 ? 'text-emerald-400' : 'text-zinc-500'
                            }
                          >
                            {p.stats.drop_pct_7d !== 0 ? `${p.stats.drop_pct_7d.toFixed(1)}%` : '—'}
                          </span>
                        </td>
                        <td className="px-3.5 py-2.5 text-right">
                          {p.cardmarket_uri ? (
                            <a
                              href={p.cardmarket_uri}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="inline-flex items-center gap-1 text-xs font-medium text-emerald-400 hover:text-emerald-300"
                            >
                              Cardmarket
                              <ExternalLink className="h-3 w-3" />
                            </a>
                          ) : (
                            '—'
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
