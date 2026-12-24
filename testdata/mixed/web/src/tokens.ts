export const status = {
  packed: { dot: 'bg-sky-500', label: 'text-sky-700' },
  sent: { dot: 'bg-emerald-500', label: 'text-emerald-700' },
} as const satisfies Record<string, { dot: string; label: string }>;

export const cols = (n: 1 | 2 | 3) => ({ 1: 'grid-cols-1', 2: 'grid-cols-2', 3: 'grid-cols-3' })[n];
