import type { Search } from '@/shared/api/client';
import { formatRUB } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

import { ExternalLink } from '@/shared/ui/ExternalLink';

/** Working companies of the city with the activity codes of the product that no source offered. */
export function RegistryBlock({ search }: { search: Search }) {
  if (search.registry.length === 0) return null;
  const t = texts.registry;
  return (
    <section className="section">
      <h2 className="h2">{t.title}</h2>
      <p className="lead">{t.lead}</p>
      <div className="registry">
        {search.registry.map((e) => (
          <div key={e.inn} className="registry-row">
            <div className="registry-name">
              <b>{e.name}</b>
              <span className="muted">
                {t.inn} {e.inn}
                {e.okved && ` · ${t.okved} ${e.okved}`}
              </span>
            </div>
            <div className="registry-revenue">
              {e.revenue ? t.revenue(formatRUB(e.revenue.rub), e.revenue.year) : t.noRevenue}
            </div>
            <div className="registry-links">
              <ExternalLink href={`https://www.rusprofile.ru/search?query=${e.inn}`}>
                {t.card}
              </ExternalLink>
              <ExternalLink
                href={`https://yandex.ru/search/?text=${encodeURIComponent(`${e.name} ${search.region}`)}`}
              >
                {t.find}
              </ExternalLink>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}
