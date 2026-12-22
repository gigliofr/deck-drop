import { useState } from 'react';
import { ExternalLink } from 'lucide-react';
import { formatEUR } from '../api';
import type { PreconEvaluation, PreconVerdict } from '../types';

const PRECON_DECK_SIZE = 100;

const VERDICT_META: Record<PreconVerdict, { label: string; badgeClass: string }> = {
  strong_buy: {
    label: 'Buy the Box · Great Value',
    badgeClass: 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300',
  },
  good_value: {
    label: 'Buy the Box',
    badgeClass: 'border-teal-500/30 bg-teal-500/10 text-teal-300',
  },
  fair: {
    label: 'About the Same',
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

interface PreconCardProps {
  precon: PreconEvaluation;
  onSelectCard: (oracleId: string) => void;
  /** Mostra il campo per confrontare il prezzo trovato in negozio. */
  askPrice?: boolean;
  /** Il nome porta alla pagina con la lista completa. */
  linked?: boolean;
}

function Stat({ label, value, tone }: { label: string; value: string; tone: string }) {
  return (
    <div>
      <div className="text-[10px] uppercase tracking-wider text-zinc-500">{label}</div>
      <div className={`mt-0.5 font-mono text-sm font-bold tabular-nums ${tone}`}>{value}</div>
    </div>
  );
}

function PriceCheck({ rebuildCost, id }: { rebuildCost: number; id: string }) {
  const [price, setPrice] = useState('');
  const value = Number.parseFloat(price.replace(',', '.'));
  const valid = Number.isFinite(value) && value > 0;
  const saving = rebuildCost - value;
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs">
      <label htmlFor={`price-${id}`} className="text-zinc-400">
        Box price you found €
      </label>
      <input
        id={`price-${id}`}
        inputMode="decimal"
        value={price}
        onChange={(e) => setPrice(e.target.value)}
        placeholder="49.90"
        className="w-20 rounded-lg border border-zinc-800 bg-zinc-950 px-2 py-1 font-mono text-zinc-100 focus:border-emerald-500 focus:outline-none"
      />
      {valid && (
        <span className={`font-semibold ${saving > 0 ? 'text-emerald-400' : 'text-rose-400'}`}>
          {saving > 0
            ? `Buy the box: ${formatEUR(saving)} less than the singles`
            : `Buy singles: ${formatEUR(-saving)} less than the box`}
        </span>
      )}
    </div>
  );
}

export default function PreconCard({ precon: p, onSelectCard, askPrice, linked }: PreconCardProps) {
  const incomplete = p.verdict === 'incomplete';
  const meta = p.verdict ? VERDICT_META[p.verdict] : null;
  const missing = p.listed_cards - p.resolved_cards;

  return (
    <div className="flex flex-col justify-between rounded-2xl border border-zinc-800/90 bg-zinc-900/40 p-5 transition hover:border-zinc-700">
      <div className="space-y-4">
        <div className="flex items-start gap-3.5">
          {p.commander_image_uri && (
            <img
              src={p.commander_image_uri}
              alt={p.commander_name || p.name}
              loading="lazy"
              className="h-20 w-14 shrink-0 rounded-lg border border-zinc-800 object-cover shadow"
            />
          )}
          <div className="min-w-0 flex-1">
            <h3 className="text-base font-bold text-zinc-100">
              {linked ? (
                <a href={`/precons/${p.id}`} className="hover:text-emerald-400">
                  {p.name}
                </a>
              ) : (
                p.name
              )}
            </h3>
            {p.release_name && (
              <p className="text-xs text-zinc-400">
                {p.release_name} {p.released_at ? `(${p.released_at.slice(0, 4)})` : ''}
              </p>
            )}
            {p.commander_name && <p className="text-xs text-zinc-500">{p.commander_name}</p>}
            {meta && (
              <span
                className={`mt-2 inline-block rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${meta.badgeClass}`}
              >
                {meta.label}
              </span>
            )}
          </div>
          {!incomplete && (
            <div className="shrink-0 text-right">
              <div className="text-[10px] uppercase tracking-wider text-zinc-500">
                Worth it below
              </div>
              <div className="font-mono text-lg font-black text-emerald-400 tabular-nums">
                {formatEUR(p.rebuild_cost_eur)}
              </div>
            </div>
          )}
        </div>

        {incomplete && (
          <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
            {p.listed_cards !== PRECON_DECK_SIZE
              ? `This list has ${p.listed_cards} cards instead of ${PRECON_DECK_SIZE}. Paste the full decklist, commander included, to get a verdict.`
              : `${missing} cards have no EUR price, so the totals below are partial.`}
            {p.unresolved && p.unresolved.length > 0 && (
              <div className="mt-1 text-amber-200/70">
                Not found: {p.unresolved.slice(0, 5).join(', ')}
                {p.unresolved.length > 5 ? ` +${p.unresolved.length - 5}` : ''}
              </div>
            )}
          </div>
        )}

        <div className="grid grid-cols-3 gap-2 rounded-xl border border-zinc-800/80 bg-zinc-950/60 p-3 text-center">
          <Stat
            label={incomplete ? 'Partial singles' : 'Rebuild cost'}
            value={formatEUR(p.rebuild_cost_eur)}
            tone="text-zinc-200"
          />
          <Stat
            label="Value of its cards"
            value={p.resale_value_eur === undefined ? 'n/a' : formatEUR(p.resale_value_eur)}
            tone="text-emerald-400"
          />
          <Stat label="Cards ≥ €2" value={formatEUR(p.cards_over_2_eur)} tone="text-amber-300" />
        </div>

        {askPrice && <PriceCheck id={p.id} rebuildCost={p.rebuild_cost_eur} />}
        {!incomplete && p.sealed_price_eur && p.net_spread_eur !== undefined ? (
          <p className="text-xs text-zinc-300">
            At {formatEUR(p.sealed_price_eur)} the box costs{' '}
            <strong>{formatEUR(Math.abs(p.net_spread_eur))}</strong>{' '}
            {p.net_spread_eur >= 0 ? 'less' : 'more'} than the singles.
          </p>
        ) : null}

        <div className="space-y-1.5">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">
            Most Valuable Cards
          </div>
          <div className="space-y-1">
            {p.top_cards.slice(0, 4).map((tc, i) => (
              <button
                key={`${tc.oracle_id}-${i}`}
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
            Find the Sealed Deck on Cardmarket
            <ExternalLink className="h-3.5 w-3.5" />
          </a>
        </div>
      )}
    </div>
  );
}
