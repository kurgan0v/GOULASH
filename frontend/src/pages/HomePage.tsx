import { Link } from '@tanstack/react-router';
import { Card, List, Tag, Typography } from 'antd';

import { useHistory } from '@/entities/queries';
import { SearchForm } from '@/features/SearchForm';
import type { Search } from '@/shared/api/client';
import { formatDateTime } from '@/shared/lib/format';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';

function statusTag(s: Search) {
  if (s.status === 'running') return <Tag color="processing">{texts.stages[s.stage]}</Tag>;
  if (s.status === 'failed') return <Tag color="error">{texts.stages.failed}</Tag>;
  return null;
}

export function HomePage() {
  useDocumentTitle(texts.documentTitle.home);
  const history = useHistory();
  const recent = history.data ?? [];
  return (
    <>
      <section className="hero">
        <h1>{texts.home.title}</h1>
        <p>{texts.home.lead}</p>
        <SearchForm withExamples />
      </section>

      {recent.length > 0 && (
        <>
          <Typography.Title level={3} className="section-title">
            {texts.home.historyTitle}
          </Typography.Title>
          <Card styles={{ body: { padding: 0 } }}>
            <List
              dataSource={recent}
              renderItem={(s) => (
                <List.Item>
                  <Link
                    to="/searches/$searchId"
                    params={{ searchId: s.id }}
                    className="history-item"
                  >
                    <span>
                      <b>{s.category}</b> · {s.region}
                    </span>
                    <span className="history-meta">
                      {statusTag(s)}
                      {formatDateTime(s.created_at)}
                    </span>
                  </Link>
                </List.Item>
              )}
            />
          </Card>
        </>
      )}

      <Typography.Title level={3} className="section-title">
        {texts.home.howTitle}
      </Typography.Title>
      <div className="steps">
        {texts.home.how.map((step, i) => (
          <Card key={step.title}>
            <div className="step-number">{i + 1}</div>
            <Typography.Title level={5} style={{ marginTop: 0 }}>
              {step.title}
            </Typography.Title>
            <Typography.Text type="secondary">{step.text}</Typography.Text>
          </Card>
        ))}
      </div>
    </>
  );
}
