import { Progress } from 'antd';

import type { Search, SearchEvent } from '@/shared/api/client';
import { texts } from '@/shared/texts';

import { SearchFeed } from '@/entities/search';

/** A running search: its stage, how many candidates are read and the live feed of its steps. */
export function SearchProgress({
  search,
  events,
}: {
  search: Search;
  events: readonly SearchEvent[];
}) {
  const analyzing = search.stage === 'analyzing' && search.found > 0;
  return (
    <section className="progress">
      <h2>{texts.progress.title}</h2>
      <p className="note">{texts.progress.note}</p>
      <b role="status">
        {texts.stages[search.stage]} · {texts.progress.counts(search.found, search.checked)}
      </b>
      {analyzing && (
        <Progress
          percent={Math.round((search.checked / search.found) * 100)}
          size="small"
          strokeColor="#2F5D50"
        />
      )}
      <SearchFeed events={events} live />
    </section>
  );
}
