import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api, unwrap, type Search, type Supplier } from '@/shared/api/client';
import { keys } from '@/shared/api/keys';

/** How often a running search is asked for its state; the event stream refreshes it sooner. */
export const pollInterval = 4000;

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
