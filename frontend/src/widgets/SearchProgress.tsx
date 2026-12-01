import { Card, Progress, Typography } from 'antd';

import type { Search, SearchEvent } from '@/shared/api/client';
import { texts } from '@/shared/texts';

import { SearchFeed } from './SearchFeed';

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
    <Card>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        {texts.progress.title}
      </Typography.Title>
      <Typography.Paragraph type="secondary">{texts.progress.note}</Typography.Paragraph>
      <Typography.Text strong role="status">
        {texts.stages[search.stage]} · {texts.progress.counts(search.found, search.checked)}
      </Typography.Text>
      {analyzing && (
        <Progress percent={Math.round((search.checked / search.found) * 100)} size="small" />
      )}
      <SearchFeed events={events} live />
    </Card>
  );
}
