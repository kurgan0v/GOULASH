import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { parseEvent, type SearchEvent } from '@/shared/api/client';

import { keys } from './queries';

/** The state of the feed of one search. */
export interface Feed {
  events: SearchEvent[];
  /** The stream said the search is over and closed. */
  ended: boolean;
}

/** Applies an event to the feed, skipping one it already has, so a replay never duplicates. */
export function append(feed: Feed, ev: SearchEvent): Feed {
  const last = feed.events.at(-1);
  if (last && ev.id <= last.id) return feed;
  return { ...feed, events: [...feed.events, ev] };
}

/**
 * Follows the journal of a search. The stream replays it from the start, so a reloaded page gets
 * every step again; on a dropped connection the browser reconnects with Last-Event-ID itself.
 */
export function useSearchEvents(searchId: string): Feed {
  const qc = useQueryClient();
  const [feed, setFeed] = useState<Feed>({ events: [], ended: false });

  useEffect(() => {
    const source = new EventSource(`/api/searches/${searchId}/events`);
    const refresh = () => void qc.invalidateQueries({ queryKey: keys.search(searchId) });
    source.onmessage = (m: MessageEvent<string>) => {
      const ev = parseEvent(m.data);
      if (!ev) return;
      setFeed((f) => append(f, ev));
      if (ev.kind === 'stage' || ev.kind === 'done' || ev.kind === 'failed') refresh();
    };
    source.addEventListener('end', () => {
      source.close();
      setFeed((f) => ({ ...f, ended: true }));
      refresh();
    });
    return () => {
      source.close();
    };
  }, [searchId, qc]);

  return feed;
}
