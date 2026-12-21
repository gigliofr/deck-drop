import { useEffect, useMemo, useState } from 'react';
import { ArrowLeft, Bell, Check, Copy } from 'lucide-react';
import { ApiError, api, formatEUR } from '../api';
import type { PreconDetail, WatchlistItem } from '../types';
import type { AlertDraft } from './AlertModal';
import PreconCard from './PreconCard';

interface PreconPageProps {
  id: string;
  onSelectCard: (oracleId: string) => void;
  onCreateAlert: (draft: AlertDraft) => void;
}

function toDecklist(p: PreconDetail): string {
  return p.cards
    .map(
      (c) =>
        `${c.quantity} ${c.name} (${c.set_code}) ${c.collector_number}${c.is_foil ? ' *F*' : ''}`
    )
    .join('\n');
}

/** Una riga per carta: le terre base compaiono nella lista con più illustrazioni. */
function toAlertItems(p: PreconDetail): WatchlistItem[] {
  const byCard = new Map<string, WatchlistItem>();
  for (const c of p.cards) {
    if (!c.oracle_id) continue;
    const item = byCard.get(c.oracle_id);
    if (item) item.quantity += c.quantity;
    else
      byCard.set(c.oracle_id, {
        oracle_id: c.oracle_id,
        card_name: c.name,
        quantity: c.quantity,
      });
  }
  return [...byCard.values()];
}

export default function PreconPage({ id, onSelectCard, onCreateAlert }: PreconPageProps) {
  const [precon, setPrecon] = useState<PreconDetail | null>(null);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let stale = false;
    setPrecon(null);
    setError('');
    api
      .getPrecon(id)
      .then((p) => !stale && setPrecon(p))
      .catch((err) => {
        if (stale) return;
        setError(
          err instanceof ApiError && err.status === 404
            ? 'This precon does not exist.'
            : 'The precon could not be loaded. Please try again in a moment.'
        );
      });
    return () => {
      stale = true;
    };
  }, [id]);

  const cards = useMemo(
    () =>
      [...(precon?.cards ?? [])].sort(
        (a, b) =>
          (b.exact_eur ?? b.cheapest_eur ?? 0) * b.quantity -
          (a.exact_eur ?? a.cheapest_eur ?? 0) * a.quantity
      ),
    [precon]
  );

  const copy = async () => {
    if (!precon) return;
    try {
      await navigator.clipboard.writeText(toDecklist(precon));
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  const priced = precon !== null && precon.verdict !== 'incomplete';

  return (
    <section className="space-y-6">
      <a
        href="/precons"
        className="inline-flex items-center gap-1.5 text-xs font-semibold text-zinc-400 hover:text-emerald-400"
      >
        <ArrowLeft className="h-3.5 w-3.5" />
        All precons
      </a>

      {error && <p className="py-8 text-center text-sm text-zinc-400">{error}</p>}
      {!precon && !error && (
        <p className="py-8 text-center text-sm text-zinc-400">Loading precon...</p>
      )}

      {precon && (
        <>
          <h1 className="text-2xl font-extrabold tracking-tight text-zinc-100 sm:text-3xl">
            {precon.name}: buy the box or the singles?
          </h1>
          <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
            <div className="space-y-4 lg:col-span-5">
              <PreconCard precon={precon} onSelectCard={onSelectCard} askPrice={priced} />
              <div className="flex flex-wrap gap-2.5">
                <button
                  type="button"
                  onClick={copy}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-zinc-800 bg-zinc-900 px-4 py-2 text-xs font-semibold text-zinc-200 hover:border-emerald-500/50"
                >
                  {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copied ? 'Copied' : 'Copy decklist'}
                </button>
                {priced && !precon.unresolved?.length && (
                  <button
                    type="button"
                    onClick={() =>
                      onCreateAlert({
                        type: 'deck',
                        name: `${precon.name} (singles)`,
                        currentPrice: precon.rebuild_cost_eur,
                        items: toAlertItems(precon),
                      })
                    }
                    className="inline-flex items-center gap-1.5 rounded-xl border border-zinc-800 bg-zinc-900 px-4 py-2 text-xs font-semibold text-zinc-200 hover:border-emerald-500/50"
                  >
                    <Bell className="h-3.5 w-3.5" />
                    Alert me when the singles drop
                  </button>
                )}
              </div>
            </div>

            <div className="overflow-x-auto rounded-2xl border border-zinc-800/90 bg-zinc-900/40 lg:col-span-7">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                  <tr>
                    <th className="px-4 py-3 font-medium">Card</th>
                    <th className="px-4 py-3 text-right font-medium">Cheapest, each</th>
                    <th className="px-4 py-3 text-right font-medium">In the box, each</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-800/60">
                  {cards.map((c) => (
                    <tr key={`${c.name}-${c.set_code}-${c.collector_number}`}>
                      <td className="px-4 py-2">
                        <button
                          type="button"
                          disabled={!c.oracle_id}
                          onClick={() => c.oracle_id && onSelectCard(c.oracle_id)}
                          className="text-left text-zinc-200 enabled:hover:text-emerald-400"
                        >
                          {c.quantity}x {c.name}
                        </button>
                        <div className="font-mono text-[11px] text-zinc-500">
                          {c.set_code} #{c.collector_number}
                          {c.is_foil ? ' · foil' : ''}
                        </div>
                      </td>
                      <td className="px-4 py-2 text-right font-mono text-xs text-zinc-300 tabular-nums">
                        {c.cheapest_eur ? formatEUR(c.cheapest_eur) : 'n/a'}
                      </td>
                      <td className="px-4 py-2 text-right font-mono text-xs text-zinc-300 tabular-nums">
                        {c.exact_eur ? formatEUR(c.exact_eur) : 'n/a'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </section>
  );
}
