import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  api,
  unwrap,
  type Saved,
  type ShortlistItem,
  type ShortlistStatus,
  type Supplier,
} from '@/shared/api/client';
import { keys, type SearchData } from '@/shared/api/keys';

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

/** Applies an entry of the shortlist to a cached search, null taking the supplier off. */
function patchSearch(data: SearchData | undefined, supplierId: string, saved: Saved | null) {
  if (!data) return data;
  return {
    ...data,
    suppliers: data.suppliers.map((s) => (s.id === supplierId ? { ...s, saved } : s)),
  };
}

/** Saves a supplier or changes its entry. */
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

/** Changes an entry from the shortlist page, where the search of the supplier is not loaded. */
export function useEditEntry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: {
      item: ShortlistItem;
      status: ShortlistStatus;
      note: string;
      remove?: boolean;
    }) => {
      if (v.remove) {
        await unwrap(api.DELETE('/shortlist/{id}', { params: { path: { id: v.item.id } } }));
        return;
      }
      await unwrap(
        api.PUT('/shortlist/{id}', {
          params: { path: { id: v.item.id } },
          body: { status: v.status, note: v.note },
        }),
      );
    },
    onMutate: async (v) => {
      await qc.cancelQueries({ queryKey: keys.shortlist });
      const before = qc.getQueryData<ShortlistItem[]>(keys.shortlist);
      qc.setQueryData<ShortlistItem[]>(keys.shortlist, (list) =>
        v.remove
          ? list?.filter((x) => x.id !== v.item.id)
          : list?.map((x) =>
              x.id === v.item.id && x.saved
                ? { ...x, saved: { ...x.saved, status: v.status, note: v.note } }
                : x,
            ),
      );
      return { before };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.before) qc.setQueryData(keys.shortlist, ctx.before);
    },
    onSettled: (_d, _e, v) => {
      void qc.invalidateQueries({ queryKey: keys.shortlist });
      void qc.invalidateQueries({ queryKey: keys.search(v.item.search.id) });
    },
  });
}
