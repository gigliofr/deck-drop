// Link di confronto prezzi per una carta, identificati dall'icona della piattaforma.
// Tutti tranne Scryfall sono ricerche per nome: i link "per prodotto" dei
// marketplace cambiano formato o finiscono dietro verifiche anti-bot, la ricerca no.

type Platform = {
  id: string;
  label: string;
  icon: string;
  url: (name: string) => string;
};

const q = encodeURIComponent;

const PLATFORMS: Platform[] = [
  {
    id: 'cardmarket',
    label: 'Cardmarket',
    icon: '/icons/cardmarket.png',
    url: (n) => `https://www.cardmarket.com/en/Magic/Products/Search?searchString=${q(n)}`,
  },
  {
    id: 'cardtrader',
    label: 'CardTrader',
    icon: '/icons/cardtrader.png',
    url: (n) => `https://www.cardtrader.com/en/search?q=${q(n)}`,
  },
  {
    id: 'mtggoldfish',
    label: 'MTGGoldfish',
    icon: '/icons/mtggoldfish.png',
    url: (n) => `https://www.mtggoldfish.com/q?query_string=${q(n)}`,
  },
  {
    id: 'tcgplayer',
    label: 'TCGplayer (USD)',
    icon: '/icons/tcgplayer.png',
    url: (n) => `https://www.tcgplayer.com/search/magic/product?q=${q(n)}&productLineName=magic`,
  },
  {
    id: 'cardkingdom',
    label: 'Card Kingdom (USD)',
    icon: '/icons/cardkingdom.png',
    url: (n) => `https://www.cardkingdom.com/catalog/search?search=header&filter%5Bname%5D=${q(n)}`,
  },
];

/** Nome da cercare: per le carte a due facce ("A // B") la faccia frontale. */
export function searchName(name: string): string {
  return name.split(' // ')[0].trim();
}

type Props = {
  name: string;
  scryfallUri?: string;
  className?: string;
};

export default function PriceLinks({ name, scryfallUri, className = '' }: Props) {
  const n = searchName(name);
  if (!n) return null;
  const links = PLATFORMS.map((p) => ({ ...p, href: p.url(n) }));
  if (scryfallUri) {
    links.push({ id: 'scryfall', label: 'Scryfall', icon: '/icons/scryfall.png', url: () => scryfallUri, href: scryfallUri });
  }
  return (
    <div className={`inline-flex flex-wrap items-center gap-1 ${className}`}>
      {links.map((l) => (
        <a
          key={l.id}
          href={l.href}
          target="_blank"
          rel="noopener noreferrer"
          title={`Prezzi su ${l.label}`}
          aria-label={`Prezzi di ${n} su ${l.label}`}
          className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900 hover:border-emerald-500/50"
        >
          <img src={l.icon} alt="" width={16} height={16} className="h-4 w-4 rounded-sm" loading="lazy" />
        </a>
      ))}
    </div>
  );
}
