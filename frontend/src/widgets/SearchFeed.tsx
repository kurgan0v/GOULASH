import {
  CheckCircleFilled,
  CloseCircleFilled,
  ExclamationCircleFilled,
  LoadingOutlined,
} from '@ant-design/icons';
import type { ReactNode } from 'react';

import type { SearchEvent } from '@/shared/api/client';
import { describe, type Line } from '@/shared/lib/feed';
import { formatUSD } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

const icons: Record<Line['tone'], ReactNode> = {
  ok: <CheckCircleFilled />,
  bad: <CloseCircleFilled />,
  warn: <ExclamationCircleFilled />,
  info: <span className="feed-dot" />,
};

interface Props {
  events: readonly SearchEvent[];
  live: boolean;
}

/** The journal of a search: an icon, the step in words and its cost in a column of its own; while live, the last line spins. */
export function SearchFeed({ events, live }: Props) {
  if (events.length === 0) {
    return <p className="muted">{texts.feed.waiting}</p>;
  }
  return (
    <ol className="feed" aria-live="polite">
      {events.map((ev) => {
        const line = describe(ev);
        return (
          <li key={ev.id} className={`feed-row feed-${line.tone}`}>
            <span className="feed-icon">{icons[line.tone]}</span>
            <span className="feed-text">{line.text}</span>
            <span className="feed-cost">
              {line.cost !== undefined && line.cost > 0 ? formatUSD(line.cost) : ''}
            </span>
          </li>
        );
      })}
      {live && (
        <li className="feed-row">
          <span className="feed-icon">
            <LoadingOutlined />
          </span>
        </li>
      )}
    </ol>
  );
}
