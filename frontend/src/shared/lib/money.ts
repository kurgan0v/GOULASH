const usd = new Intl.NumberFormat('en-US', {
  style: 'currency',
  currency: 'USD',
  minimumFractionDigits: 3,
  maximumFractionDigits: 3,
});

/** Formats a cost in dollars with a tenth of a cent: $0.043. */
export function formatUSD(n: number): string {
  return n > 0 && n < 0.0005 ? '<$0.001' : usd.format(n);
}

const rub = new Intl.NumberFormat('ru-RU', { notation: 'compact', maximumFractionDigits: 1 });

/** Formats roubles compactly: 1,7 млрд ₽. */
export function formatRUB(n: number): string {
  return `${rub.format(n)} ₽`;
}
