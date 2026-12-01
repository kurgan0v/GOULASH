import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  api,
  unwrap,
  type Saved,
  type Search,
  type ShortlistStatus,
  type Supplier,
} from '@/shared/api/client';

/** How often a running search is asked for its state; the event stream refreshes it sooner. */
export const pollInterval = 4000;

export const keys = {
  history: ['searches'] as const,
  search: (id: string) => ['searches', id] as const,
  shortlist: ['shortlist'] as const,
};

export function useHistory() {
  return useQuery({
    queryKey: keys.history,
    queryFn: async () => (await unwrap(api.GET('/searches'))).searches,
  });
}

/** The search with its suppliers; asked again every pollInterval while it runs. */
export function useSearch(id: string) {
  return useQuery({
    queryKey: keys.search(id),
    queryFn: () => unwrap(api.GET('/searches/{id}', { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.search.status === 'running' ? pollInterval : false),
  });
}

export function useStartSearch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: { category: string; region: string }) =>
      (await unwrap(api.POST('/searches', { body: input }))).search,
    onSuccess: (search: Search) => {
      void qc.invalidateQueries({ queryKey: keys.history, exact: true });
      qc.setQueryData(keys.search(search.id), (old: { suppliers: Supplier[] } | undefined) => ({
        search,
        suppliers: old?.suppliers ?? [],
      }));
    },
  });
}

export function useShortlist() {
  return useQuery({
    queryKey: keys.shortlist,
    queryFn: async () => (await unwrap(api.GET('/shortlist'))).items,
  });
}

interface SaveInput {
  supplier: Supplier;
  searchId: string;
  status: ShortlistStatus;
  note: string;
}

interface SearchData {
  search: Search;
  suppliers: Supplier[];
}

/** Applies an entry of the shortlist to a cached search, null taking the supplier off. */
function patchSearch(data: SearchData | undefined, supplierId: string, saved: Saved | null) {
  if (!data) return data;
  return {
    ...data,
    suppliers: data.suppliers.map((s) => (s.id === supplierId ? { ...s, saved } : s)),
  };
}

/**
 * Saves a supplier or changes its entry. The interface shows the change at once and takes it back
 * if the service refuses it.
 */
export function useSave() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ supplier, status, note }: SaveInput) =>
      (
        await unwrap(
          api.PUT('/shortlist/{id}', {
            params: { path: { id: supplier.id } },
            body: { status, note },
          }),
        )
      ).saved,
    onMutate: async ({ supplier, searchId, status, note }) => {
      await qc.cancelQueries({ queryKey: keys.search(searchId) });
      const before = qc.getQueryData<SearchData>(keys.search(searchId));
      const optimistic: Saved = { status, note, updated_at: new Date().toISOString() };
      qc.setQueryData<SearchData>(keys.search(searchId), (d) =>
        patchSearch(d, supplier.id, optimistic),
      );
      return { before };
    },
    onError: (_err, { searchId }, ctx) => {
      if (ctx?.before) qc.setQueryData(keys.search(searchId), ctx.before);
    },
    onSuccess: (saved, { supplier, searchId }) => {
      qc.setQueryData<SearchData>(keys.search(searchId), (d) => patchSearch(d, supplier.id, saved));
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.shortlist }),
  });
}

export function useUnsave() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ supplierId }: { supplierId: string; searchId: string }) =>
      unwrap(api.DELETE('/shortlist/{id}', { params: { path: { id: supplierId } } })),
    onMutate: async ({ supplierId, searchId }) => {
      await qc.cancelQueries({ queryKey: keys.search(searchId) });
      const before = qc.getQueryData<SearchData>(keys.search(searchId));
      qc.setQueryData<SearchData>(keys.search(searchId), (d) => patchSearch(d, supplierId, null));
      return { before };
    },
    onError: (_err, { searchId }, ctx) => {
      if (ctx?.before) qc.setQueryData(keys.search(searchId), ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.shortlist }),
  });
}
