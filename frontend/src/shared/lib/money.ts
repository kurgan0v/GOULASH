const usd = new Intl.NumberFormat('en-US', {
  style: 'currency',
  currency: 'USD',
  minimumFractionDigits: 3,
  maximumFractionDigits: 3,
});

/** Formats a cost in dollars with a tenth of a cent: $0.043. */
export function formatUSD(n: number): string {
  return usd.format(n);
}
