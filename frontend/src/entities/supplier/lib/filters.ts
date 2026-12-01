import type { Supplier } from '@/shared/api/client';

export interface Filters {
  inRegion: boolean;
  withPhone: boolean;
  withCertificates: boolean;
  withPrice: boolean;
  manufacturers: boolean;
  exact: boolean;
}

export const noFilters: Filters = {
  inRegion: false,
  withPhone: false,
  withCertificates: false,
  withPrice: false,
  manufacturers: false,
  exact: false,
};

export type Sort = 'score' | 'completeness' | 'name';

/** How many of the facts a buyer asks about the card has. */
export function completeness(s: Supplier): number {
  return [
    s.phones.length > 0,
    s.emails.length > 0,
    s.website !== '',
    s.min_order !== '',
    s.price !== '',
    s.delivery !== '',
    s.certificates.length > 0,
    s.inn !== '',
    s.serves_region !== 'unknown' && s.serves_region !== '',
  ].filter(Boolean).length;
}

/** Keeps the suppliers that pass every chosen filter and orders them. */
export function filterAndSort(list: readonly Supplier[], f: Filters, sort: Sort): Supplier[] {
  const out = list.filter(
    (s) =>
      (!f.inRegion || s.serves_region === 'yes') &&
      (!f.withPhone || s.phones.length > 0) &&
      (!f.withCertificates || s.certificates.length > 0) &&
      (!f.withPrice || s.price !== '') &&
      (!f.manufacturers || s.kind === 'manufacturer') &&
      (!f.exact || s.category_fit === 'exact'),
  );
  const byPosition = (a: Supplier, b: Supplier) => a.position - b.position;
  switch (sort) {
    case 'score':
      return out.sort(byPosition);
    case 'completeness':
      return out.sort((a, b) => completeness(b) - completeness(a) || byPosition(a, b));
    case 'name':
      return out.sort((a, b) => a.name.localeCompare(b.name, 'ru') || byPosition(a, b));
  }
}
