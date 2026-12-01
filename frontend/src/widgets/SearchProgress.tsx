import { Card, Progress, Steps, Typography } from 'antd';

import type { Search } from '@/shared/api/client';
import { texts } from '@/shared/texts';

const order = [
  'discovering',
  'reading_sites',
  'analyzing',
  'checking_companies',
  'ranking',
] as const;

/** Where a running search stands, refreshed while it runs. */
export function SearchProgress({ search }: { search: Search }) {
  const current = Math.max(
    0,
    order.findIndex((s) => s === search.stage),
  );
  const analyzing = search.stage === 'analyzing' && search.found > 0;
  const percent = analyzing ? Math.round((search.checked / search.found) * 100) : undefined;
  return (
    <Card>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        {texts.progress.title}
      </Typography.Title>
      <Typography.Paragraph type="secondary">{texts.progress.note}</Typography.Paragraph>
      <Steps
        className="progress-steps"
        orientation="vertical"
        size="small"
        current={search.stage === 'queued' ? -1 : current}
        items={order.map((stage, i) => ({
          title: texts.stages[stage],
          status:
            i < current
              ? 'finish'
              : i === current && search.stage !== 'queued'
                ? 'process'
                : 'wait',
        }))}
      />
      <Typography.Text type="secondary" role="status">
        {search.stage === 'queued'
          ? texts.stages.queued
          : texts.progress.counts(search.found, search.checked)}
      </Typography.Text>
      {percent !== undefined && <Progress percent={percent} size="small" />}
    </Card>
  );
}
