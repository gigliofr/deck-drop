export type PricingMode = 'cheapest_printing' | 'exact_set';

export interface CardStats {
  avg_30d_eur: number;
  min_90d_eur: number;
  max_90d_eur: number;
  drop_pct_7d: number;
  drop_pct_30d?: number;
}

export interface CurrentPrices {
  eur: number;
  eur_foil?: number;
  usd?: number;
}

export interface Card {
  scryfall_id: string;
  oracle_id: string;
  name: string;
  set_code: string;
  set_name: string;
  collector_number: string;
  rarity: string;
  type_line?: string;
  mana_cost?: string;
  image_uri: string;
  back_image_uri?: string;
  scryfall_uri: string;
  cardmarket_uri?: string;
  released_at?: string;
  current_prices: CurrentPrices;
  stats: CardStats;
  updated_at: string;
}

export interface CardSearchVariant {
  scryfall_id: string;
  set_code: string;
  set_name: string;
  collector_number: string;
  rarity: string;
  eur: number;
  eur_foil?: number;
  image_uri?: string;
  cardmarket_uri?: string;
}

export interface CardSearchResult {
  oracle_id: string;
  name: string;
  type_line?: string;
  mana_cost?: string;
  cheapest_eur: number;
  cheapest_printing: CardSearchVariant;
  variants: CardSearchVariant[];
}

export interface CardDetailResponse {
  oracle_id: string;
  name: string;
  type_line?: string;
  mana_cost?: string;
  cheapest_eur: number;
  stats: CardStats;
  printings: Card[];
  price_history: { date: string; eur: number }[];
}

export interface WatchlistItem {
  oracle_id: string;
  scryfall_id?: string;
  card_name?: string;
  set_code?: string;
  collector_number?: string;
  quantity: number;
  is_foil?: boolean;
}

export interface DeckLineBreakdown {
  quantity: number;
  name: string;
  oracle_id: string;
  scryfall_id: string;
  set_code: string;
  set_name: string;
  collector_number: string;
  rarity: string;
  section: 'main' | 'commander' | 'sideboard';
  is_foil?: boolean;
  exact_match: boolean;
  unit_eur: number;
  line_eur: number;
  pct_of_total: number;
  avg_30d_eur: number;
  drop_pct_7d: number;
  image_uri?: string;
  back_image_uri?: string;
  cardmarket_uri?: string;
  scryfall_uri?: string;
}

export interface AnalyzeDeckResponse {
  pricing_mode: PricingMode;
  total_eur: number;
  total_cards: number;
  unique_cards: number;
  items: DeckLineBreakdown[];
  cost_drivers: DeckLineBreakdown[];
  history_30d: { date: string; total_eur: number }[];
  unresolved?: string[];
  warnings?: string[];
  watchlist_items: WatchlistItem[];
}

export interface Watchlist {
  id: string;
  telegram_chat_id: string;
  type: 'card' | 'deck';
  name: string;
  target_price_eur: number;
  items: WatchlistItem[];
  last_known_price_eur: number;
  last_alerted_at?: string;
  last_alerted_price_eur?: number;
  missing_cards?: string[];
  active: boolean;
  created_at: string;
}

export interface HealthResponse {
  status: string;
  db: string;
  cards_indexed: number;
  telegram_bot_enabled: boolean;
  telegram_bot_username?: string;
  donation_url?: string;
  etl: {
    running: boolean;
    last_run_at?: string;
    last_success_at?: string;
    cards_stored: number;
  };
}

export interface PreconTopCard {
  name: string;
  oracle_id: string;
  quantity: number;
  unit_eur: number;
  line_eur: number;
  image_uri?: string;
  cardmarket_uri?: string;
}

export type PreconVerdict = 'strong_buy' | 'good_value' | 'fair' | 'overpriced' | 'incomplete';

export interface PreconEvaluation {
  id: string;
  name: string;
  release_name?: string;
  set_code?: string;
  released_at?: string;
  commander_name?: string;
  commander_image_uri?: string;
  cardmarket_product_uri?: string;
  /** Costo per rifarlo con le stampe più economiche: sotto questo prezzo conviene la scatola. */
  rebuild_cost_eur: number;
  /** Valore delle stampe esatte contenute; assente se troppe non hanno un prezzo. */
  resale_value_eur?: number;
  cards_over_2_eur: number;
  listed_cards: number;
  resolved_cards: number;
  unresolved?: string[];
  sealed_price_eur?: number;
  net_spread_eur?: number;
  value_ratio?: number;
  roi_pct?: number;
  verdict?: PreconVerdict;
  top_cards: PreconTopCard[];
}

export interface PreconCardLine {
  name: string;
  oracle_id?: string;
  quantity: number;
  set_code: string;
  collector_number: string;
  is_foil?: boolean;
  cheapest_eur?: number;
  /** Prezzo della stampa contenuta nella scatola. */
  exact_eur?: number;
}

export interface PreconDetail extends PreconEvaluation {
  cards: PreconCardLine[];
}
