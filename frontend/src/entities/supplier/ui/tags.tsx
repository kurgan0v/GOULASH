import { SafetyCertificateOutlined } from '@ant-design/icons';

import type { Supplier } from '@/shared/api/client';
import { formatRUB } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

/** Whether the supplier works in the region of the search. */
export function RegionTag({ supplier: s }: { supplier: Supplier }) {
  if (s.serves_region === 'yes')
    return <span className="pill pill-ok">{texts.card.servesRegion.yes}</span>;
  if (s.serves_region === 'no')
    return <span className="pill pill-bad">{texts.card.servesRegion.no}</span>;
  return <span className="pill">{texts.card.servesRegion.unknown}</span>;
}

/** The state of the company in the register in a short pill, when it was found there. */
export function CompanyTag({ supplier: s }: { supplier: Supplier }) {
  const c = s.company;
  if (!c) return null;
  return (
    <span className={c.status === 'active' ? 'pill pill-ok' : 'pill pill-bad'}>
      <SafetyCertificateOutlined />
      {texts.companyStatus[c.status]}
    </span>
  );
}

/** The register entry as plain text for the grid of facts: the state, the year of registration and the revenue. */
export function CompanyFact({ supplier: s }: { supplier: Supplier }) {
  const c = s.company;
  if (!c) return null;
  const year = c.registered_at ? new Date(c.registered_at).getFullYear() : null;
  const details = [
    year !== null && c.status === 'active' ? texts.card.registered(year) : '',
    c.revenue && c.status === 'active'
      ? texts.card.revenue(formatRUB(c.revenue.rub), c.revenue.year)
      : '',
  ].filter(Boolean);
  return (
    <>
      <span className={c.status === 'active' ? 'fact-ok' : 'fact-bad'}>
        {texts.companyStatus[c.status]}
      </span>
      {details.length > 0 && `, ${details.join(', ')}`}
    </>
  );
}
