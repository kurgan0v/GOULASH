import { Link } from '@tanstack/react-router';

import { useHistory } from '@/entities/search';
import { SearchForm } from '@/features/search-form';
import type { Search } from '@/shared/api/client';
import { formatDateTime } from '@/shared/lib/format';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';

function statusPill(s: Search) {
  if (s.status === 'running')
    return <span className="pill pill-accent">{texts.stages[s.stage]}</span>;
  if (s.status === 'failed') return <span className="pill pill-bad">{texts.stages.failed}</span>;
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
        <section className="section">
          <h2 className="h2">{texts.home.historyTitle}</h2>
          <div className="history">
            {recent.map((s) => (
              <Link
                key={s.id}
                to="/searches/$searchId"
                params={{ searchId: s.id }}
                className="history-item"
              >
                <span>
                  <b>{s.category}</b> · {s.region}
                </span>
                <span className="history-meta">
                  {statusPill(s)} {formatDateTime(s.created_at)}
                </span>
              </Link>
            ))}
          </div>
        </section>
      )}

      <section className="section">
        <h2 className="h2">{texts.home.howTitle}</h2>
        <div className="steps">
          {texts.home.how.map((step, i) => (
            <div key={step.title} className="tile">
              <div className="step-number">{i + 1}</div>
              <h3>{step.title}</h3>
              <p>{step.text}</p>
            </div>
          ))}
        </div>
      </section>
    </>
  );
}
