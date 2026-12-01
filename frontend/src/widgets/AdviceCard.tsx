import { BulbOutlined } from '@ant-design/icons';

import type { Search, Supplier } from '@/shared/api/client';
import { texts } from '@/shared/texts';

interface Props {
  advice: NonNullable<Search['advice']>;
  suppliers: readonly Supplier[];
}

/** The model's short answer to "whom to contact first", linking to the cards it names. */
export function AdviceCard({ advice, suppliers }: Props) {
  return (
    <section className="advice">
      <h2>
        <BulbOutlined /> {texts.advice.title}
      </h2>
      <p className="note">{texts.advice.subtitle}</p>
      {advice.summary && <p>{advice.summary}</p>}
      {advice.picks.length > 0 && (
        <>
          <b>{texts.advice.first}</b>
          <ol className="advice-picks">
            {advice.picks.map((p) => {
              const s = suppliers.find((x) => x.position === p.position);
              if (!s) return null;
              return (
                <li key={p.position}>
                  <a href={`#supplier-${p.position}`}>{s.name}</a> — {p.why}
                </li>
              );
            })}
          </ol>
        </>
      )}
    </section>
  );
}
