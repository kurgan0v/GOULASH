import { Popover } from 'antd';

import type { Supplier } from '@/shared/api/client';
import { texts } from '@/shared/texts';

/** The base points every card starts with; the rest are the reasons. */
const basePoints = 10;

function scoreClass(score: number) {
  if (score >= 60) return 'score score-high';
  if (score >= 35) return 'score score-mid';
  return 'score score-low';
}

/** The score of a supplier; a click shows the rules that made it. */
export function ScoreBadge({ supplier }: { supplier: Supplier }) {
  const content = (
    <ul className="reasons">
      <li>
        <span>{texts.reasonsBase}</span>
        <b>+{basePoints}</b>
      </li>
      {supplier.reasons.map((r) => (
        <li key={r.code} className={r.points < 0 ? 'reason-minus' : undefined}>
          <span>{texts.reasons[r.code]}</span>
          <b>
            {r.points > 0 ? '+' : ''}
            {r.points}
          </b>
        </li>
      ))}
    </ul>
  );
  return (
    <Popover content={content} title={texts.card.scoreHint} trigger="click">
      <button
        type="button"
        className={scoreClass(supplier.score)}
        aria-label={`${texts.card.score}: ${supplier.score}. ${texts.card.scoreHint}`}
      >
        {supplier.score}
      </button>
    </Popover>
  );
}
