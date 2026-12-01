import { BulbOutlined } from '@ant-design/icons';
import { Card, Typography } from 'antd';

import type { Search, Supplier } from '@/shared/api/client';
import { texts } from '@/shared/texts';

interface Props {
  advice: NonNullable<Search['advice']>;
  suppliers: readonly Supplier[];
}

/** The model's short answer to "whom to contact first", linking to the cards it names. */
export function AdviceCard({ advice, suppliers }: Props) {
  return (
    <Card className="advice">
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        <BulbOutlined /> {texts.advice.title}
      </Typography.Title>
      <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
        {texts.advice.subtitle}
      </Typography.Paragraph>
      {advice.summary && <Typography.Paragraph>{advice.summary}</Typography.Paragraph>}
      {advice.picks.length > 0 && (
        <>
          <Typography.Text strong>{texts.advice.first}</Typography.Text>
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
    </Card>
  );
}
