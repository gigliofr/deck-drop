import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { formatEUR } from '../api';

interface Point {
  date: string;
  value: number;
}

interface PriceChartProps {
  data: Point[];
  avgLine?: number;
  height?: number;
  accent?: 'emerald' | 'indigo';
}

export default function PriceChart({
  data,
  avgLine,
  height = 220,
  accent = 'emerald',
}: PriceChartProps) {
  if (!data || data.length === 0) {
    return (
      <div
        style={{ height }}
        className="flex items-center justify-center rounded-xl border border-zinc-800/80 bg-zinc-900/40 text-xs text-zinc-500"
      >
        Historical price series will populate after daily Scryfall snapshots.
      </div>
    );
  }

  const strokeColor = accent === 'emerald' ? '#10b981' : '#818cf8';
  const gradientId = `priceGrad-${accent}`;

  return (
    <div style={{ width: '100%', height }}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={strokeColor} stopOpacity={0.32} />
              <stop offset="95%" stopColor={strokeColor} stopOpacity={0.0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="#27272a" vertical={false} />
          <XAxis
            dataKey="date"
            tick={{ fill: '#71717a', fontSize: 11 }}
            tickFormatter={(v: string) => v.slice(5)}
            axisLine={false}
            tickLine={false}
          />
          <YAxis
            tick={{ fill: '#71717a', fontSize: 11 }}
            tickFormatter={(v: number) => `€${v.toFixed(0)}`}
            axisLine={false}
            tickLine={false}
            width={46}
            domain={['auto', 'auto']}
          />
          <Tooltip
            contentStyle={{
              backgroundColor: '#09090b',
              borderColor: '#27272a',
              borderRadius: '0.75rem',
              fontSize: '12px',
            }}
            labelStyle={{ color: '#a1a1aa', marginBottom: 4 }}
            formatter={(val: number) => [formatEUR(val), 'Market EUR']}
          />
          {avgLine && avgLine > 0 ? (
            <ReferenceLine
              y={avgLine}
              stroke="#f59e0b"
              strokeDasharray="4 4"
              label={{
                value: `30d Avg ${formatEUR(avgLine)}`,
                fill: '#fbbf24',
                fontSize: 10,
                position: 'insideTopRight',
              }}
            />
          ) : null}
          <Area
            type="monotone"
            dataKey="value"
            stroke={strokeColor}
            strokeWidth={2}
            fillOpacity={1}
            fill={`url(#${gradientId})`}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}
