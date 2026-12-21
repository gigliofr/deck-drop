import { useEffect, useMemo, useState } from 'react';
import {
  ArrowDownUp,
  Bell,
  Flame,
  Layers,
  PackageCheck,
  Radar,
  Search,
  Sparkles,
  TrendingDown,
} from 'lucide-react';
import { api, formatEUR } from './api';
import { bootSession } from './session';
import type {
  AnalyzeDeckResponse,
  Card,
  CardSearchResult,
  DeckLineBreakdown,
  HealthResponse,
  PricingMode,
} from './types';
import PriceChart from './components/PriceChart';
import CardDetailModal from './components/CardDetailModal';
import AlertModal, { type AlertDraft } from './components/AlertModal';
import PreconPage from './components/PreconPage';
import PreconView from './components/PreconView';
import PriceLinks from './components/PriceLinks';

const SAMPLE_DECKLIST = `// Sample Midrange Shell — Paste any Arena, Moxfield or MTGO list
2 Sheoldred, the Apocalypse (DMU) 107
1 Maha, Its Feathers Night (BLB) 100
2 The One Ring (LTR) 246
4 Orcish Bowmasters (LTR) 103
4 Thoughtseize (2XM) 109
4 Fatal Push (2XM) 93
4 Lightning Bolt (STA) 42
12 Swamp (FDN) 276`;

const DRIVER_COLORS = [
  'bg-emerald-500',
  'bg-teal-400',
  'bg-cyan-400',
  'bg-indigo-400',
  'bg-amber-400',
];

type SortKey = 'line_eur' | 'unit_eur' | 'pct_of_total' | 'drop_pct_7d' | 'name';

type AppTab = 'analyzer' | 'dips' | 'precons';

function resolveTabFromPath(pathname: string): AppTab {
  if (pathname.startsWith('/dips')) return 'dips';
  if (pathname.startsWith('/precons')) return 'precons';
  return 'analyzer';
}

function preconIdFromPath(pathname: string): string | null {
  const match = /^\/precons\/([^/]+)\/?$/.exec(pathname);
  return match ? decodeURIComponent(match[1]) : null;
}

const TAB_TITLES: Record<AppTab, string> = {
  analyzer: 'DeckDrop · MTG deck prices in EUR and price drop alerts',
  dips: 'MTG price dips this week in EUR · DeckDrop',
  precons: 'Commander precons: buy the box or the singles? · DeckDrop',
};

export default function App() {
  const [activeTab, setActiveTab] = useState<AppTab>(() =>
    resolveTabFromPath(window.location.pathname)
  );
  const [preconId, setPreconId] = useState<string | null>(() =>
    preconIdFromPath(window.location.pathname)
  );
  const [health, setHealth] = useState<HealthResponse | null>(null);

  // Browser collegato alla chat Telegram (cookie di sessione HttpOnly impostato dal server)
  const [connected, setConnected] = useState(false);
  const [linkError, setLinkError] = useState('');

  // Autocomplete search
  const [searchQuery, setSearchQuery] = useState('');
  const [searchResults, setSearchResults] = useState<CardSearchResult[]>([]);
  const [searchOpen, setSearchOpen] = useState(false);

  // Deck Analyzer state
  const [deckText, setDeckText] = useState(SAMPLE_DECKLIST);
  const [pricingMode, setPricingMode] = useState<PricingMode>('cheapest_printing');
  const [analyzing, setAnalyzing] = useState(false);
  const [analyzeError, setAnalyzeError] = useState('');
  const [analysis, setAnalysis] = useState<AnalyzeDeckResponse | null>(null);
  const [sortKey, setSortKey] = useState<SortKey>('line_eur');
  const [sortAsc, setSortAsc] = useState(false);

  // Price Dips Radar state
  const [dips, setDips] = useState<Card[]>([]);
  const [loadingDips, setLoadingDips] = useState(false);
  const [minDipPrice, setMinDipPrice] = useState(2.0);
  const [strictDipOnly, setStrictDipOnly] = useState(true);
  const [dipView, setDipView] = useState<'established' | 'recent'>('established');

  // Modals
  const [selectedOracleId, setSelectedOracleId] = useState<string | null>(null);
  const [alertModalOpen, setAlertModalOpen] = useState(false);
  const [alertDraft, setAlertDraft] = useState<AlertDraft | null>(null);

  useEffect(() => {
    api.health().then(setHealth).catch(() => {});
  }, []);

  useEffect(() => {
    bootSession()
      .then((s) => {
        setConnected(s.connected);
        setLinkError(s.linkError || '');
        if (s.fromLink || window.location.hash === '#alerts') setAlertModalOpen(true);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    const onPop = () => {
      const tab = resolveTabFromPath(window.location.pathname);
      setActiveTab(tab);
      setPreconId(preconIdFromPath(window.location.pathname));
      document.title = TAB_TITLES[tab];
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const switchTab = (tab: AppTab) => {
    setActiveTab(tab);
    setPreconId(null);
    // Il titolo della prima pagina lo mette il server; qui si aggiorna quando si cambia sezione.
    document.title = TAB_TITLES[tab];
    const targetPath = tab === 'dips' ? '/dips' : tab === 'precons' ? '/precons' : '/';
    if (window.location.pathname !== targetPath) {
      window.history.pushState({}, '', targetPath);
    }
  };

  // Debounced card search
  useEffect(() => {
    const q = searchQuery.trim();
    if (q.length < 2) {
      setSearchResults([]);
      return;
    }
    const timer = window.setTimeout(() => {
      api
        .searchCards(q)
        .then((res) => {
          setSearchResults(res);
          setSearchOpen(true);
        })
        .catch(() => {});
    }, 180);
    return () => window.clearTimeout(timer);
  }, [searchQuery]);

  // Load Price Dips when opening /dips or changing filters
  useEffect(() => {
    if (activeTab !== 'dips') return;
    // Una risposta lenta della vista precedente non deve sovrascrivere quella attuale.
    let stale = false;
    setLoadingDips(true);
    api
      .listDips(minDipPrice, strictDipOnly ? -15.0 : -0.01, 36, dipView)
      .then((items) => !stale && setDips(items))
      .catch(() => !stale && setDips([]))
      .finally(() => !stale && setLoadingDips(false));
    return () => {
      stale = true;
    };
  }, [activeTab, minDipPrice, strictDipOnly, dipView]);

  const handleAnalyze = async (modeOverride?: PricingMode) => {
    const mode = modeOverride || pricingMode;
    setAnalyzing(true);
    setAnalyzeError('');
    try {
      const res = await api.analyzeDeck(deckText, mode);
      setAnalysis(res);
    } catch (err) {
      setAnalyzeError(err instanceof Error ? err.message : 'Analisi fallita');
    } finally {
      setAnalyzing(false);
    }
  };

  const sortedItems = useMemo(() => {
    if (!analysis) return [];
    const copy = [...analysis.items];
    copy.sort((a: DeckLineBreakdown, b: DeckLineBreakdown) => {
      let cmp = 0;
      if (sortKey === 'name') {
        cmp = a.name.localeCompare(b.name);
      } else {
        cmp = a[sortKey] - b[sortKey];
      }
      return sortAsc ? cmp : -cmp;
    });
    return copy;
  }, [analysis, sortKey, sortAsc]);

  const toggleSort = (key: SortKey) => {
    if (sortKey === key) {
      setSortAsc((v) => !v);
    } else {
      setSortKey(key);
      setSortAsc(key === 'name' || key === 'drop_pct_7d');
    }
  };

  const openAlertFor = (draft: AlertDraft | null) => {
    setAlertDraft(draft);
    setAlertModalOpen(true);
  };

  const topDriversPct = useMemo(() => {
    if (!analysis) return 0;
    return analysis.cost_drivers.reduce((acc, d) => acc + d.pct_of_total, 0);
  }, [analysis]);

  return (
    <div className="flex min-h-screen flex-col bg-zinc-950 text-zinc-100">
      {/* Top Navbar */}
      <header className="sticky top-0 z-30 border-b border-zinc-800/80 bg-zinc-950/90 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <div className="flex w-full flex-wrap items-center gap-x-6 gap-y-3 sm:w-auto sm:flex-nowrap">
            <button
              type="button"
              onClick={() => switchTab('analyzer')}
              className="flex items-center gap-2.5 text-left"
            >
              <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-teal-600 font-mono text-sm font-black text-zinc-950 shadow-lg shadow-emerald-500/20">
                DD
              </div>
              <div>
                <span className="text-base font-extrabold tracking-tight text-zinc-100">
                  DeckDrop
                </span>
                <span className="ml-2 hidden rounded-md border border-emerald-500/30 bg-emerald-500/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-emerald-400 sm:inline">
                  EUR · MVP
                </span>
              </div>
            </button>

            <nav className="flex w-full items-center gap-1 sm:w-auto rounded-xl border border-zinc-800 bg-zinc-900/70 p-1">
              <button
                type="button"
                onClick={() => switchTab('analyzer')}
                className={`flex flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg px-2 py-1.5 sm:flex-none sm:px-3 text-xs font-semibold transition ${
                  activeTab === 'analyzer'
                    ? 'bg-zinc-800 text-emerald-400 shadow'
                    : 'text-zinc-400 hover:text-zinc-200'
                }`}
              >
                <Layers className="h-3.5 w-3.5" />
                Deck Analyzer
              </button>
              <button
                type="button"
                onClick={() => switchTab('dips')}
                className={`flex flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg px-2 py-1.5 sm:flex-none sm:px-3 text-xs font-semibold transition ${
                  activeTab === 'dips'
                    ? 'bg-zinc-800 text-emerald-400 shadow'
                    : 'text-zinc-400 hover:text-zinc-200'
                }`}
              >
                <Radar className="h-3.5 w-3.5" />
                Price Dips
              </button>
              <button
                type="button"
                onClick={() => switchTab('precons')}
                className={`flex flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg px-2 py-1.5 sm:flex-none sm:px-3 text-xs font-semibold transition ${
                  activeTab === 'precons'
                    ? 'bg-zinc-800 text-emerald-400 shadow'
                    : 'text-zinc-400 hover:text-zinc-200'
                }`}
              >
                <PackageCheck className="h-3.5 w-3.5" />
                Precons
              </button>
            </nav>
          </div>

          {/* Card Autocomplete Search + My Alerts */}
          <div className="flex flex-1 items-center justify-end gap-2.5 sm:max-w-md">
            <div className="relative flex-1">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-500" />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                onFocus={() => searchResults.length > 0 && setSearchOpen(true)}
                onBlur={() => window.setTimeout(() => setSearchOpen(false), 180)}
                placeholder="Search any MTG card (EUR & 90d chart)..."
                className="w-full rounded-xl border border-zinc-800 bg-zinc-900/90 py-1.5 pl-9 pr-3 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-emerald-500 focus:outline-none sm:text-sm"
              />

              {searchOpen && searchResults.length > 0 && (
                <div className="absolute left-0 right-0 top-full mt-1.5 max-h-80 overflow-y-auto rounded-xl border border-zinc-800 bg-zinc-950 p-1.5 shadow-2xl">
                  {searchResults.map((item) => (
                    <button
                      key={item.oracle_id}
                      type="button"
                      onMouseDown={() => {
                        setSelectedOracleId(item.oracle_id);
                        setSearchOpen(false);
                      }}
                      className="flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-xs hover:bg-zinc-900"
                    >
                      <div className="min-w-0 pr-2">
                        <div className="truncate font-semibold text-zinc-100">{item.name}</div>
                        <div className="truncate text-[11px] text-zinc-500">
                          {item.cheapest_printing.set_code} #{item.cheapest_printing.collector_number}{' '}
                          · {item.variants.length} printing{item.variants.length > 1 ? 's' : ''}
                        </div>
                      </div>
                      <span className="shrink-0 rounded-md bg-emerald-500/15 px-2 py-0.5 font-mono font-bold text-emerald-400 tabular-nums">
                        {formatEUR(item.cheapest_eur)}
                      </span>
                    </button>
                  ))}
                </div>
              )}
            </div>

            <button
              type="button"
              onClick={() => openAlertFor(null)}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-semibold text-zinc-200 hover:border-emerald-500/50 hover:text-emerald-300"
            >
              <Bell className="h-3.5 w-3.5 text-emerald-400" />
              <span className="hidden sm:inline">Alerts</span>
              {connected && <span className="h-2 w-2 rounded-full bg-emerald-400" />}
            </button>
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6 sm:px-6 sm:py-8">
        {activeTab === 'analyzer' ? (
          <div className="space-y-8">
            {/* Hero Decklist Input */}
            <section className="grid gap-6 lg:grid-cols-12">
              <div className="space-y-4 lg:col-span-5">
                <div>
                  <h1 className="text-2xl font-extrabold tracking-tight text-zinc-100 sm:text-3xl">
                    Decklist EUR Cost & Dip Analyzer
                  </h1>
                  <p className="mt-1 text-sm text-zinc-400">
                    Paste your Arena, Moxfield, or MTGO decklist to uncover top cost drivers, 30-day
                    EUR price history, and set instant Telegram drop alerts.
                  </p>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-800 bg-zinc-900/60 p-1.5">
                  <button
                    type="button"
                    onClick={() => {
                      setPricingMode('cheapest_printing');
                      if (analysis) handleAnalyze('cheapest_printing');
                    }}
                    className={`flex-1 rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                      pricingMode === 'cheapest_printing'
                        ? 'bg-emerald-500 text-zinc-950 shadow'
                        : 'text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Cheapest Printing
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setPricingMode('exact_set');
                      if (analysis) handleAnalyze('exact_set');
                    }}
                    className={`flex-1 rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                      pricingMode === 'exact_set'
                        ? 'bg-emerald-500 text-zinc-950 shadow'
                        : 'text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Exact Set Code
                  </button>
                </div>

                <div className="relative">
                  <textarea
                    value={deckText}
                    onChange={(e) => setDeckText(e.target.value)}
                    rows={11}
                    spellCheck={false}
                    placeholder="4 Lightning Bolt&#10;1 Maha, Its Feathers Night (BLB) 100"
                    className="w-full rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4 font-mono text-xs leading-relaxed text-zinc-100 placeholder:text-zinc-600 focus:border-emerald-500 focus:outline-none"
                  />
                  <button
                    type="button"
                    onClick={() => setDeckText(SAMPLE_DECKLIST)}
                    className="absolute bottom-3 right-3 rounded-lg border border-zinc-700/80 bg-zinc-900/90 px-2.5 py-1 text-[11px] text-zinc-400 hover:text-zinc-200"
                  >
                    Sample Deck
                  </button>
                </div>

                {analyzeError && (
                  <div className="rounded-xl border border-rose-500/30 bg-rose-950/40 px-4 py-2.5 text-xs text-rose-300">
                    {analyzeError}
                  </div>
                )}

                <button
                  type="button"
                  onClick={() => handleAnalyze()}
                  disabled={analyzing || !deckText.trim()}
                  className="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 px-5 py-3 text-sm font-bold text-zinc-950 shadow-lg shadow-emerald-500/15 transition hover:bg-emerald-400 disabled:opacity-50"
                >
                  <Sparkles className="h-4 w-4" />
                  {analyzing ? 'Analyzing Cardmarket EUR Prices...' : 'Analyze Deck Cost'}
                </button>
              </div>

              {/* Right Column: Summary & 30d Trend */}
              <div className="lg:col-span-7">
                {!analysis ? (
                  <div className="flex h-full min-h-[340px] flex-col items-center justify-center rounded-2xl border border-dashed border-zinc-800 bg-zinc-900/20 p-8 text-center">
                    <Layers className="h-10 w-10 text-zinc-700" />
                    <h2 className="mt-3 text-base font-semibold text-zinc-300">
                      Ready to Analyze Your Decklist
                    </h2>
                    <p className="mt-1 max-w-md text-xs text-zinc-500">
                      Click &ldquo;Analyze Deck Cost&rdquo; to calculate total Cardmarket EUR value,
                      spot the top 5 cost drivers, and view the 30-day deck cost curve.
                    </p>
                    {health && (
                      <p className="mt-4 rounded-full border border-zinc-800 bg-zinc-900 px-3 py-1 font-mono text-[11px] text-zinc-400">
                        Indexed printings: {health.cards_indexed.toLocaleString()}
                      </p>
                    )}
                  </div>
                ) : (
                  <div className="space-y-5 rounded-2xl border border-zinc-800 bg-zinc-900/40 p-5 sm:p-6">
                    <div className="flex flex-wrap items-start justify-between gap-4">
                      <div>
                        <div className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
                          Total Estimated Deck Cost ({analysis.total_cards} cards)
                        </div>
                        <div className="mt-1 flex items-baseline gap-3">
                          <span className="font-mono text-3xl font-black text-emerald-400 tabular-nums sm:text-4xl">
                            {formatEUR(analysis.total_eur)}
                          </span>
                          <span className="rounded-md border border-zinc-800 bg-zinc-900 px-2 py-0.5 text-xs text-zinc-400">
                            {analysis.pricing_mode === 'cheapest_printing'
                              ? 'Cheapest Printings'
                              : 'Exact Set Printings'}
                          </span>
                        </div>
                      </div>

                      <button
                        type="button"
                        onClick={() =>
                          openAlertFor({
                            type: 'deck',
                            name: `Watched Deck (${analysis.total_cards} cards)`,
                            currentPrice: analysis.total_eur,
                            items: analysis.watchlist_items,
                          })
                        }
                        className="inline-flex items-center gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-2.5 text-xs font-bold text-emerald-300 transition hover:bg-emerald-500 hover:text-zinc-950"
                      >
                        <Bell className="h-4 w-4" />
                        Set Deck Price Alert
                      </button>
                    </div>

                    {/* Top 5 Cost Drivers Bar */}
                    <div className="space-y-2.5">
                      <div className="flex items-center justify-between text-xs">
                        <span className="flex items-center gap-1.5 font-semibold text-zinc-300">
                          <Flame className="h-3.5 w-3.5 text-amber-400" />
                          Top 5 Cost Drivers ({topDriversPct.toFixed(1)}% of total budget)
                        </span>
                      </div>

                      <div className="flex h-3 w-full overflow-hidden rounded-full bg-zinc-800">
                        {analysis.cost_drivers.map((drv, idx) => (
                          <div
                            key={drv.scryfall_id}
                            style={{ width: `${Math.max(2, drv.pct_of_total)}%` }}
                            className={`${DRIVER_COLORS[idx % DRIVER_COLORS.length]} transition-all`}
                            title={`${drv.quantity}x ${drv.name}: ${formatEUR(drv.line_eur)} (${drv.pct_of_total}%)`}
                          />
                        ))}
                      </div>

                      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                        {analysis.cost_drivers.map((drv, idx) => (
                          <button
                            key={drv.scryfall_id}
                            type="button"
                            onClick={() => setSelectedOracleId(drv.oracle_id)}
                            className="flex items-center justify-between rounded-xl border border-zinc-800/80 bg-zinc-950/60 px-3 py-2 text-left text-xs hover:border-zinc-700"
                          >
                            <div className="flex min-w-0 items-center gap-2 pr-2">
                              <span
                                className={`h-2.5 w-2.5 shrink-0 rounded-full ${DRIVER_COLORS[idx % DRIVER_COLORS.length]}`}
                              />
                              <span className="truncate font-medium text-zinc-200">
                                {drv.quantity}x {drv.name}
                              </span>
                            </div>
                            <span className="shrink-0 font-mono font-semibold text-zinc-100 tabular-nums">
                              {formatEUR(drv.line_eur)}{' '}
                              <span className="text-zinc-500">({drv.pct_of_total.toFixed(0)}%)</span>
                            </span>
                          </button>
                        ))}
                      </div>
                    </div>

                    {/* 30-Day Deck Cost Trend */}
                    <div className="space-y-1.5 pt-1">
                      <div className="text-xs font-semibold uppercase tracking-wider text-zinc-400">
                        30-Day Historical Deck Cost (EUR)
                      </div>
                      <PriceChart
                        data={analysis.history_30d.map((h) => ({ date: h.date, value: h.total_eur }))}
                        height={185}
                        accent="indigo"
                      />
                    </div>

                    {(analysis.unresolved?.length || analysis.warnings?.length) ? (
                      <div className="space-y-1 rounded-xl border border-amber-500/30 bg-amber-950/20 p-3 text-xs text-amber-300">
                        {analysis.unresolved && analysis.unresolved.length > 0 && (
                          <div>
                            <strong>Unresolved cards:</strong> {analysis.unresolved.join(', ')}
                          </div>
                        )}
                        {analysis.warnings?.map((w, i) => (
                          <div key={i}>{w}</div>
                        ))}
                      </div>
                    ) : null}
                  </div>
                )}
              </div>
            </section>

            {/* Full Sortable Breakdown Table */}
            {analysis && (
              <section className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-bold uppercase tracking-wider text-zinc-300">
                    Line-by-Line Card Breakdown ({analysis.items.length} unique entries)
                  </h2>
                  <span className="text-xs text-zinc-500">
                    Click any card row to inspect 90d trend & all editions
                  </span>
                </div>

                <div className="overflow-x-auto rounded-2xl border border-zinc-800 bg-zinc-900/30">
                  <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 bg-zinc-900/80 text-xs uppercase text-zinc-400">
                      <tr>
                        <th className="px-4 py-3">Qty</th>
                        <th className="px-4 py-3">
                          <button
                            type="button"
                            onClick={() => toggleSort('name')}
                            className="inline-flex items-center gap-1 hover:text-zinc-100"
                          >
                            Card <ArrowDownUp className="h-3 w-3" />
                          </button>
                        </th>
                        <th className="px-4 py-3">Printing</th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort('unit_eur')}
                            className="inline-flex items-center gap-1 hover:text-zinc-100"
                          >
                            Unit EUR <ArrowDownUp className="h-3 w-3" />
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort('line_eur')}
                            className="inline-flex items-center gap-1 hover:text-zinc-100"
                          >
                            Subtotal <ArrowDownUp className="h-3 w-3" />
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort('pct_of_total')}
                            className="inline-flex items-center gap-1 hover:text-zinc-100"
                          >
                            % Deck <ArrowDownUp className="h-3 w-3" />
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort('drop_pct_7d')}
                            className="inline-flex items-center gap-1 hover:text-zinc-100"
                          >
                            7d Diff <ArrowDownUp className="h-3 w-3" />
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">Links</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-zinc-800/60">
                      {sortedItems.map((it) => (
                        <tr
                          key={`${it.section}-${it.scryfall_id}-${it.is_foil ? 'f' : 'n'}`}
                          onClick={() => setSelectedOracleId(it.oracle_id)}
                          className="cursor-pointer transition hover:bg-zinc-900/70"
                        >
                          <td className="px-4 py-3 font-mono text-xs text-zinc-400 tabular-nums">
                            {it.quantity}x
                          </td>
                          <td className="px-4 py-3">
                            <div className="flex items-center gap-2">
                              <span className="font-medium text-zinc-100">{it.name}</span>
                              {it.section !== 'main' && (
                                <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] uppercase text-zinc-400">
                                  {it.section}
                                </span>
                              )}
                              {it.is_foil && (
                                <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-amber-300">
                                  Foil
                                </span>
                              )}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <span className="rounded bg-zinc-800/90 px-2 py-0.5 font-mono text-xs uppercase text-zinc-300">
                              {it.set_code} #{it.collector_number}
                            </span>
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-zinc-300 tabular-nums">
                            {formatEUR(it.unit_eur)}
                          </td>
                          <td className="px-4 py-3 text-right font-mono font-bold text-zinc-100 tabular-nums">
                            {formatEUR(it.line_eur)}
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-xs text-zinc-400 tabular-nums">
                            {it.pct_of_total.toFixed(1)}%
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-xs tabular-nums">
                            {it.drop_pct_7d !== 0 ? (
                              <span
                                className={
                                  it.drop_pct_7d <= -10
                                    ? 'rounded-full bg-emerald-500/15 px-2 py-0.5 font-semibold text-emerald-400'
                                    : it.drop_pct_7d < 0
                                      ? 'text-emerald-400'
                                      : 'text-rose-400'
                                }
                              >
                                {it.drop_pct_7d > 0 ? '+' : ''}
                                {it.drop_pct_7d.toFixed(1)}%
                              </span>
                            ) : (
                              <span className="text-zinc-600">—</span>
                            )}
                          </td>
                          <td
                            className="px-4 py-3 text-right"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <PriceLinks name={it.name} scryfallUri={it.scryfall_uri} className="justify-end" />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            )}
          </div>
        ) : activeTab === 'precons' ? (
          preconId ? (
            <PreconPage
              id={preconId}
              onSelectCard={(oid) => setSelectedOracleId(oid)}
              onCreateAlert={openAlertFor}
            />
          ) : (
            <PreconView onSelectCard={(oid) => setSelectedOracleId(oid)} />
          )
        ) : (
          /* View 2: Price Dips Radar (/dips) */
          <section className="space-y-6">
            <div className="flex flex-wrap items-end justify-between gap-4">
              <div>
                <h1 className="text-2xl font-extrabold tracking-tight text-zinc-100 sm:text-3xl">
                  Price Anomaly & Weekly Dip Radar
                </h1>
                <p className="mt-1 text-sm text-zinc-400">
                  {dipView === 'established'
                    ? 'The cheapest printing of each card, down this week and at least 10% below its 30-day average. Releases younger than 60 days are listed separately.'
                    : 'Cards released in the last 60 days. Prices usually keep falling after launch, so waiting often pays off.'}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2.5">
                <div className="flex rounded-xl border border-zinc-800 bg-zinc-900 p-1">
                  {(
                    [
                      ['established', 'Real Dips'],
                      ['recent', 'New Releases'],
                    ] as const
                  ).map(([view, label]) => (
                    <button
                      key={view}
                      type="button"
                      aria-pressed={dipView === view}
                      onClick={() => setDipView(view)}
                      className={`rounded-lg px-3 py-1 text-xs font-semibold transition ${
                        dipView === view
                          ? 'bg-zinc-800 text-emerald-400'
                          : 'text-zinc-400 hover:text-zinc-200'
                      }`}
                    >
                      {label}
                    </button>
                  ))}
                </div>
                <select
                  value={minDipPrice}
                  onChange={(e) => setMinDipPrice(Number(e.target.value))}
                  className="rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs font-medium text-zinc-200 focus:border-emerald-500 focus:outline-none"
                >
                  <option value={2}>Min Price: €2.00+</option>
                  <option value={5}>Min Price: €5.00+</option>
                  <option value={10}>Min Price: €10.00+</option>
                  <option value={25}>Min Price: €25.00+</option>
                </select>

                <button
                  type="button"
                  onClick={() => setStrictDipOnly((v) => !v)}
                  className={`rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                    strictDipOnly
                      ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                      : 'border-zinc-800 bg-zinc-900 text-zinc-400'
                  }`}
                >
                  {strictDipOnly ? 'Drops ≥ 15% Only' : 'Showing All Weekly Drops'}
                </button>
              </div>
            </div>

            {loadingDips ? (
              <div className="py-16 text-center text-sm text-zinc-400">
                Scanning market dips...
              </div>
            ) : dips.length === 0 ? (
              <div className="rounded-2xl border border-zinc-800 bg-zinc-900/30 p-10 text-center">
                <TrendingDown className="mx-auto h-8 w-8 text-zinc-600" />
                <p className="mt-2 text-sm font-medium text-zinc-300">
                  No cards currently match this dip threshold.
                </p>
                <p className="mt-1 text-xs text-zinc-500">
                  Try toggling &ldquo;Showing All Weekly Drops&rdquo; or wait for the next daily
                  04:00 UTC Scryfall snapshot.
                </p>
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {dips.map((card) => (
                  <div
                    key={card.scryfall_id}
                    className="group flex gap-3.5 rounded-2xl border border-zinc-800/90 bg-zinc-900/40 p-3.5 transition hover:border-zinc-700 hover:bg-zinc-900/70"
                  >
                    {card.image_uri ? (
                      <img
                        src={card.image_uri}
                        alt={card.name}
                        loading="lazy"
                        onClick={() => setSelectedOracleId(card.oracle_id)}
                        className="h-32 w-24 shrink-0 cursor-pointer rounded-xl border border-zinc-800 object-cover shadow"
                      />
                    ) : null}

                    <div className="flex min-w-0 flex-1 flex-col justify-between">
                      <div>
                        <div className="flex items-start justify-between gap-2">
                          <button
                            type="button"
                            onClick={() => setSelectedOracleId(card.oracle_id)}
                            className="truncate text-left text-sm font-bold text-zinc-100 hover:text-emerald-400"
                          >
                            {card.name}
                          </button>
                          <span className="shrink-0 rounded-full bg-emerald-500/20 px-2 py-0.5 font-mono text-xs font-bold text-emerald-400 tabular-nums">
                            {card.stats.drop_pct_7d.toFixed(1)}%
                          </span>
                        </div>
                        <div className="mt-0.5 text-xs text-zinc-500">
                          <span className="font-mono uppercase text-zinc-400">
                            {card.set_code} #{card.collector_number}
                          </span>{' '}
                          · <span className="capitalize">{card.rarity}</span>
                        </div>

                        <div className="mt-2.5 flex items-baseline gap-2">
                          <span className="font-mono text-lg font-black text-zinc-100 tabular-nums">
                            {formatEUR(card.current_prices.eur)}
                          </span>
                          {card.stats.avg_30d_eur > 0 && (
                            <span className="font-mono text-xs text-zinc-500 line-through tabular-nums">
                              30d {formatEUR(card.stats.avg_30d_eur)}
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="mt-3 flex items-center gap-2">
                        <PriceLinks name={card.name} scryfallUri={card.scryfall_uri} className="flex-1" />
                        <button
                          type="button"
                          onClick={() =>
                            openAlertFor({
                              type: 'card',
                              name: card.name,
                              currentPrice: card.current_prices.eur,
                              items: [
                                { oracle_id: card.oracle_id, card_name: card.name, quantity: 1 },
                              ],
                            })
                          }
                          className="inline-flex items-center justify-center rounded-lg border border-zinc-700 p-1.5 text-zinc-300 hover:border-emerald-500/50 hover:text-emerald-400"
                          title="Set Telegram Price Alert"
                        >
                          <Bell className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}
      </main>

      {/* Mandatory Wizards of the Coast Fan Content Policy Footer */}
      <footer className="mt-12 border-t border-zinc-900 bg-zinc-950 py-6 text-xs text-zinc-500">
        <div className="mx-auto flex max-w-7xl flex-col justify-between gap-3 px-4 sm:flex-row sm:items-center sm:px-6">
          <p className="max-w-3xl leading-relaxed">
            DeckDrop is unofficial Fan Content permitted under the Wizards of the Coast Fan Content
            Policy. Not approved/endorsed by Wizards. Portions of the materials used are property of
            Wizards of the Coast. ©Wizards of the Coast LLC. Price data provided by Scryfall.
          </p>
          <div className="flex shrink-0 flex-wrap items-center gap-4 text-xs">
            <a
              href="/privacy"
              className="font-medium text-zinc-400 underline decoration-zinc-700 underline-offset-4 hover:text-emerald-400"
            >
              Privacy Policy (GDPR)
            </a>
            {health?.donation_url && (
              <a
                href={health.donation_url}
                target="_blank"
                rel="noopener noreferrer"
                className="font-medium text-zinc-400 underline decoration-zinc-700 underline-offset-4 hover:text-emerald-400"
              >
                Support DeckDrop
              </a>
            )}
            {health?.etl?.last_success_at && (
              <span className="font-mono text-[11px] text-zinc-600">
                Last ETL: {new Date(health.etl.last_success_at).toLocaleString()}
              </span>
            )}
          </div>
        </div>
      </footer>

      {/* Card Detail 90-Day Chart Modal */}
      <CardDetailModal
        oracleId={selectedOracleId}
        onClose={() => setSelectedOracleId(null)}
        onCreateAlert={(target) => {
          setSelectedOracleId(null);
          openAlertFor(target);
        }}
      />

      {/* Telegram Alert Creation & Active Watches Modal */}
      <AlertModal
        open={alertModalOpen}
        draft={alertDraft}
        connected={connected}
        linkError={linkError}
        botUsername={health?.telegram_bot_username}
        onConnectedChange={(value) => {
          setConnected(value);
          setLinkError('');
        }}
        onClose={() => setAlertModalOpen(false)}
      />
    </div>
  );
}
