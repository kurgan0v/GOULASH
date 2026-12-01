import {
  CheckCircleFilled,
  CloseCircleFilled,
  ExclamationCircleFilled,
  LoadingOutlined,
} from '@ant-design/icons';
import { Timeline, Typography } from 'antd';
import type { ReactNode } from 'react';

import type { SearchEvent } from '@/shared/api/client';
import { describe, type Line } from '@/shared/lib/feed';
import { formatUSD } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

const icons: Record<Line['tone'], ReactNode> = {
  ok: <CheckCircleFilled style={{ color: '#15803d' }} />,
  bad: <CloseCircleFilled style={{ color: '#9ca3af' }} />,
  warn: <ExclamationCircleFilled style={{ color: '#b45309' }} />,
  info: undefined,
};

interface Props {
  events: readonly SearchEvent[];
  live: boolean;
}

/** The journal of a search as a timeline; while live, the last line spins. */
export function SearchFeed({ events, live }: Props) {
  if (events.length === 0) {
    return <Typography.Text type="secondary">{texts.feed.waiting}</Typography.Text>;
  }
  const items = events.map((ev) => {
    const line = describe(ev);
    return {
      key: ev.id,
      icon: icons[line.tone],
      content: (
        <span className={`feed-line feed-${line.tone}`}>
          {line.text}
          {line.cost !== undefined && line.cost > 0 && (
            <span className="feed-cost">{formatUSD(line.cost)}</span>
          )}
        </span>
      ),
    };
  });
  if (live) items.push({ key: -1, icon: <LoadingOutlined />, content: <span /> });
  return (
    <div className="feed" aria-live="polite">
      <Timeline items={items} />
    </div>
  );
}
