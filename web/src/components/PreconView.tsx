import { useEffect, useMemo, useState } from 'react';
import { Calculator, PackageCheck, Search, Sparkles } from 'lucide-react';
import { api } from '../api';
import type { PreconEvaluation } from '../types';
import PreconCard from './PreconCard';

interface PreconViewProps {
  onSelectCard: (oracleId: string) => void;
}

const PAGE_SIZE = 12;

type SortKey = 'newest' | 'resale' | 'rebuild';

const SORTS: Record<
  SortKey,
  { label: string; compare: (a: PreconEvaluation, b: PreconEvaluation) => number }
> = {
  // Il server li manda già dal più recente.
  newest: { label: 'Newest first', compare: () => 0 },
  resale: {
    label: 'Highest card value',
    compare: (a, b) => (b.resale_value_eur ?? 0) - (a.resale_value_eur ?? 0),
  },
  rebuild: {
    label: 'Most expensive to rebuild',
    compare: (a, b) => b.rebuild_cost_eur - a.rebuild_cost_eur,
  },
};

export default function PreconView({ onSelectCard }: PreconViewProps) {
  const [precons, setPrecons] = useState<PreconEvaluation[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<SortKey>('newest');
  const [visible, setVisible] = useState(PAGE_SIZE);

  // Custom Sealed Calculator
  const [showCalc, setShowCalc] = useState(false);
  const [customName, setCustomName] = useState('Custom Commander Precon');
  const [customSealed, setCustomSealed] = useState('49.90');
  const [customDecklist, setCustomDecklist] = useState('');
  const [customResult, setCustomResult] = useState<PreconEvaluation | null>(null);
  const [evaluating, setEvaluating] = useState(false);
  const [calcError, setCalcError] = useState('');

  useEffect(() => {
    setLoading(true);
    api
      .listPrecons()
      .then(setPrecons)
      .catch(() => setLoadError(true))
      .finally(() => setLoading(false));
  }, []);

  const handleEvaluateCustom = async (e: React.FormEvent) => {
    e.preventDefault();
    const price = Number.parseFloat(customSealed);
    if (!Number.isFinite(price) || price <= 0) {
      setCalcError('Enter a valid sealed box price in EUR (> 0).');
      return;
    }
    setEvaluating(true);
    setCalcError('');
    try {
      const res = await api.evaluatePrecon({
        name: customName,
        sealed_price_eur: price,
        decklist: customDecklist,
      });
      setCustomResult(res);
    } catch (err) {
      setCalcError(err instanceof Error ? err.message : 'Evaluation failed');
    } finally {
      setEvaluating(false);
    }
  };

  const shown = useMemo(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    return precons
      .filter((p) => {
        const text =
          `${p.name} ${p.commander_name} ${p.release_name} ${p.set_code} ${p.released_at?.slice(0, 4)}`.toLowerCase();
        return words.every((w) => text.includes(w));
      })
      .sort(SORTS[sort].compare);
  }, [precons, query, sort]);

  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-extrabold tracking-tight text-zinc-100 sm:text-3xl">
            Buy the Precon or the Singles?
          </h1>
          <p className="mt-1 text-sm text-zinc-400">
            Every Commander precon with its full 100-card list. If the box costs less than
            rebuilding it from singles, buy the box. Shipping is not included.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setShowCalc((v) => !v)}
          className="inline-flex items-center gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-2 text-xs font-bold text-emerald-300 transition hover:bg-emerald-500 hover:text-zinc-950"
        >
          <Calculator className="h-4 w-4" />
          {showCalc ? 'Hide Custom Precon Calculator' : 'Custom Sealed EV Calculator'}
        </button>
      </div>

      {showCalc && (
        <div className="grid gap-6 rounded-2xl border border-zinc-800 bg-zinc-900/50 p-5 lg:grid-cols-12">
          <form onSubmit={handleEvaluateCustom} className="space-y-3.5 lg:col-span-6">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="block text-xs font-medium text-zinc-400">
                  Precon / Box Title
                </label>
                <input
                  type="text"
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100 focus:border-emerald-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-400">
                  Sealed Box Price (€ EUR)
                </label>
                <input
                  type="number"
                  step="0.01"
                  min="1"
                  value={customSealed}
                  onChange={(e) => setCustomSealed(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-xs text-zinc-100 focus:border-emerald-500 focus:outline-none"
                  required
                />
              </div>
            </div>

            <div>
              <label className="block text-xs font-medium text-zinc-400">
                Precon Decklist (Arena / Moxfield / Text)
              </label>
              <textarea
                rows={5}
                required
                placeholder={
                  'Paste all 100 cards, commander included\n1 Sol Ring\n1 Arcane Signet\n...'
                }
                value={customDecklist}
                onChange={(e) => setCustomDecklist(e.target.value)}
                className="mt-1 w-full rounded-xl border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs text-zinc-100 focus:border-emerald-500 focus:outline-none"
              />
            </div>

            {calcError && <p className="text-xs text-rose-400">{calcError}</p>}

            <button
              type="submit"
              disabled={evaluating}
              className="inline-flex items-center gap-2 rounded-xl bg-emerald-500 px-4 py-2 text-xs font-bold text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5" />
              {evaluating ? 'Calculating EV...' : 'Evaluate Sealed vs Singles'}
            </button>
          </form>

          <div className="lg:col-span-6">
            {customResult ? (
              <PreconCard precon={customResult} onSelectCard={onSelectCard} />
            ) : (
              <div className="flex h-full min-h-[200px] flex-col items-center justify-center rounded-xl border border-dashed border-zinc-800 p-6 text-center text-xs text-zinc-500">
                <PackageCheck className="mb-2 h-7 w-7 text-zinc-700" />
                Enter any store offer price + precon list to check if cracking it for singles is
                profitable.
              </div>
            )}
          </div>
        </div>
      )}

      {loading ? (
        <div className="py-16 text-center text-sm text-zinc-400">
          Calculating live Precon EV against single card prices...
        </div>
      ) : precons.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-zinc-800 p-8 text-center text-sm text-zinc-400">
          {loadError
            ? 'Precons could not be loaded. Please try again in a moment.'
            : 'No precon can be valued yet. Prices are refreshed every day at 04:00 UTC.'}
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="relative min-w-0 basis-full sm:max-w-sm sm:flex-1 sm:basis-auto">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-500" />
              <input
                type="search"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setVisible(PAGE_SIZE);
                }}
                aria-label="Search precons"
                placeholder="Name, commander, set or year"
                className="w-full rounded-xl border border-zinc-800 bg-zinc-900 py-2 pl-9 pr-3 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-emerald-500 focus:outline-none"
              />
            </div>
            <select
              value={sort}
              onChange={(e) => {
                setSort(e.target.value as SortKey);
                setVisible(PAGE_SIZE);
              }}
              aria-label="Sort precons"
              className="rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs font-medium text-zinc-200 focus:border-emerald-500 focus:outline-none"
            >
              {Object.entries(SORTS).map(([key, { label }]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
            <span className="text-xs text-zinc-500">
              {shown.length} of {precons.length}
            </span>
          </div>

          {shown.length === 0 && (
            <p className="py-8 text-center text-sm text-zinc-400">No precon matches your search.</p>
          )}
          <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
            {shown.slice(0, visible).map((p) => (
              <PreconCard key={p.id} precon={p} onSelectCard={onSelectCard} askPrice linked />
            ))}
          </div>
          {shown.length > visible && (
            <button
              type="button"
              onClick={() => setVisible((n) => n + PAGE_SIZE)}
              className="mx-auto block rounded-xl border border-zinc-800 bg-zinc-900 px-5 py-2 text-xs font-semibold text-zinc-200 hover:border-emerald-500/50"
            >
              Show more
            </button>
          )}
        </>
      )}
    </section>
  );
}
