import { useEffect, useState } from 'react';
import { Calculator, ExternalLink, PackageCheck, Sparkles } from 'lucide-react';
import { api, formatEUR } from '../api';
import type { PreconEvaluation, PreconVerdict } from '../types';

interface PreconViewProps {
  onSelectCard: (oracleId: string) => void;
}

const VERDICT_META: Record<PreconVerdict, { label: string; badgeClass: string }> = {
  strong_buy: {
    label: 'Strong Buy · High EV',
    badgeClass: 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300',
  },
  good_value: {
    label: 'Positive EV',
    badgeClass: 'border-teal-500/30 bg-teal-500/10 text-teal-300',
  },
  fair: {
    label: 'Fair Market Price',
    badgeClass: 'border-amber-500/30 bg-amber-500/10 text-amber-300',
  },
  overpriced: {
    label: 'Buy Singles Instead',
    badgeClass: 'border-rose-500/30 bg-rose-500/10 text-rose-300',
  },
  incomplete: {
    label: 'Incomplete List · No Verdict',
    badgeClass: 'border-zinc-600 bg-zinc-800/60 text-zinc-300',
  },
};

const PRECON_DECK_SIZE = 100;

export default function PreconView({ onSelectCard }: PreconViewProps) {
  const [precons, setPrecons] = useState<PreconEvaluation[]>([]);
  const [loading, setLoading] = useState(true);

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
      .catch(() => setPrecons([]))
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

  const renderCard = (p: PreconEvaluation) => {
    const meta = VERDICT_META[p.verdict] || VERDICT_META.incomplete;
    const incomplete = p.verdict === 'incomplete';
    const unpriced = p.listed_cards - p.resolved_cards;
    return (
      <div
        key={p.id}
        className="flex flex-col justify-between rounded-2xl border border-zinc-800/90 bg-zinc-900/40 p-5 transition hover:border-zinc-700"
      >
        <div className="space-y-4">
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-start gap-3.5">
              {p.commander_image_uri ? (
                <img
                  src={p.commander_image_uri}
                  alt={p.commander_name || p.name}
                  loading="lazy"
                  className="h-20 w-14 shrink-0 rounded-lg border border-zinc-800 object-cover shadow"
                />
              ) : null}
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="text-base font-bold text-zinc-100">{p.name}</h3>
                  {p.set_code && (
                    <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-300">
                      {p.set_code}
                    </span>
                  )}
                </div>
                {p.release_name && (
                  <p className="text-xs text-zinc-400">
                    {p.release_name} {p.release_year ? `(${p.release_year})` : ''}
                  </p>
                )}
                <span
                  className={`mt-2 inline-block rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${meta.badgeClass}`}
                >
                  {meta.label}
                </span>
              </div>
            </div>

            {!incomplete && (
              <div className="text-right">
                <div
                  className={`font-mono text-lg font-black tabular-nums ${
                    p.roi_pct >= 0 ? 'text-emerald-400' : 'text-rose-400'
                  }`}
                >
                  {p.roi_pct >= 0 ? '+' : ''}
                  {p.roi_pct.toFixed(1)}%
                </div>
                <div className="font-mono text-[11px] text-zinc-500">
                  {p.value_ratio.toFixed(2)}x EV
                </div>
              </div>
            )}
          </div>

          {incomplete && (
            <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
              {p.listed_cards !== PRECON_DECK_SIZE
                ? `This list has ${p.listed_cards} cards instead of ${PRECON_DECK_SIZE}. Paste the full decklist, commander included, to get a verdict.`
                : `${unpriced} cards have no EUR price, so the totals below are partial.`}
              {p.unresolved && p.unresolved.length > 0 && (
                <div className="mt-1 text-amber-200/70">
                  Not found: {p.unresolved.slice(0, 5).join(', ')}
                  {p.unresolved.length > 5 ? ` +${p.unresolved.length - 5}` : ''}
                </div>
              )}
            </div>
          )}

          <div className="grid grid-cols-3 gap-2 rounded-xl border border-zinc-800/80 bg-zinc-950/60 p-3 text-center">
            <div>
              <div className="text-[10px] uppercase tracking-wider text-zinc-500">Sealed Box</div>
              <div className="mt-0.5 font-mono text-sm font-bold text-zinc-200 tabular-nums">
                {formatEUR(p.sealed_price_eur)}
              </div>
            </div>
            <div className="border-x border-zinc-800/80">
              <div className="text-[10px] uppercase tracking-wider text-zinc-500">
                {incomplete ? 'Partial Singles' : 'Total Singles'}
              </div>
              <div className="mt-0.5 font-mono text-sm font-bold text-emerald-400 tabular-nums">
                {formatEUR(p.total_singles_eur)}
              </div>
            </div>
            <div>
              <div className="text-[10px] uppercase tracking-wider text-zinc-500">Singles ≥ €2</div>
              <div className="mt-0.5 font-mono text-sm font-bold text-amber-300 tabular-nums">
                {formatEUR(p.cards_over_2_eur)}
              </div>
            </div>
          </div>

          <div className="space-y-1.5">
            <div className="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">
              Top Value Singles Included
            </div>
            <div className="space-y-1">
              {p.top_cards.slice(0, 4).map((tc) => (
                <button
                  key={tc.oracle_id}
                  type="button"
                  onClick={() => onSelectCard(tc.oracle_id)}
                  className="flex w-full items-center justify-between rounded-lg px-2 py-1 text-left text-xs hover:bg-zinc-800/70"
                >
                  <span className="truncate text-zinc-200">
                    {tc.quantity}x {tc.name}
                  </span>
                  <span className="ml-2 shrink-0 font-mono font-semibold text-zinc-100 tabular-nums">
                    {formatEUR(tc.line_eur)}
                  </span>
                </button>
              ))}
            </div>
          </div>
        </div>

        {p.cardmarket_product_uri && (
          <div className="mt-4 border-t border-zinc-800/80 pt-3">
            <a
              href={p.cardmarket_product_uri}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-zinc-800 px-3 py-2 text-xs font-semibold text-zinc-100 transition hover:bg-zinc-700"
            >
              Check Sealed Deck on Cardmarket
              <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
        )}
      </div>
    );
  };

  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-extrabold tracking-tight text-zinc-100 sm:text-3xl">
            Sealed Precon EV vs. Single Card Value
          </h1>
          <p className="mt-1 text-sm text-zinc-400">
            Identify undervalued Commander Precons where high-value singles (&ge; €2.00) beat the
            sealed box price.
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
            <div className="grid gap-3 sm:grid-cols-2">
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
              renderCard(customResult)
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
          The precon catalog is being rebuilt with full 100-card lists. In the meantime, check any
          deck with the calculator above.
        </div>
      ) : (
        <div className="grid gap-5 md:grid-cols-2">{precons.map(renderCard)}</div>
      )}
    </section>
  );
}
