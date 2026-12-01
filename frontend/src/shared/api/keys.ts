import type { Search, Supplier } from './client';

/** Keys of the server data in the query cache, shared by every slice that reads or changes it. */
export const keys = {
  history: ['searches'] as const,
  search: (id: string) => ['searches', id] as const,
  shortlist: ['shortlist'] as const,
};

/** A search with its suppliers, as the cache keeps it. */
export interface SearchData {
  search: Search;
  suppliers: Supplier[];
}
