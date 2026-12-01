import {
  EnvironmentOutlined,
  GlobalOutlined,
  MailOutlined,
  PhoneOutlined,
  StarFilled,
} from '@ant-design/icons';
import { Checkbox, Tooltip } from 'antd';
import type { ReactNode } from 'react';

import type { Supplier } from '@/shared/api/client';
import { formatPhone, hostOf } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

import { ExternalLink } from './ExternalLink';
import { SaveControl } from './SaveControl';
import { ScoreBadge } from './ScoreBadge';
import { CompanyTag, RegionTag } from './tags';

function Fact({ label, children }: { label: string; children: ReactNode }) {
  const empty =
    children === '' || children === null || (Array.isArray(children) && children.length === 0);
  return (
    <div>
      <div className="fact-label">{label}</div>
      <div className={empty ? 'fact-value fact-empty' : 'fact-value'}>
        {empty ? texts.card.noData : children}
      </div>
    </div>
  );
}

interface Props {
  supplier: Supplier;
  searchId: string;
  compared: boolean;
  onCompare: (id: string, on: boolean) => void;
}

/** One supplier: score, who it is, the terms a buyer asks about, contacts and sources. */
export function SupplierCard({ supplier: s, searchId, compared, onCompare }: Props) {
  const sources = s.sources.filter(
    (src, i) => s.sources.findIndex((x) => x.kind === src.kind) === i,
  );
  return (
    <article id={`supplier-${s.position}`} className="supplier-card">
      <div className="card-head">
        <ScoreBadge supplier={s} />
        <div className="card-title">
          <h3>{s.name}</h3>
          <div className="tags">
            <span className={s.kind === 'manufacturer' ? 'pill pill-dark' : 'pill'}>
              {texts.kinds[s.kind]}
            </span>
            {s.category_fit === 'likely' && (
              <Tooltip title={texts.card.likelyHint}>
                <span className="pill pill-warn">{texts.card.likely}</span>
              </Tooltip>
            )}
            <RegionTag supplier={s} />
            <CompanyTag supplier={s} />
            {s.rating && (
              <span className="pill">
                <StarFilled />
                {texts.card.rating(
                  s.rating.value,
                  s.rating.reviews,
                  texts.ratingSources[s.rating.source],
                )}
              </span>
            )}
          </div>
        </div>
      </div>

      {s.summary && <p className="card-summary">{s.summary}</p>}

      <div className="facts">
        <Fact label={texts.card.minOrder}>{s.min_order}</Fact>
        <Fact label={texts.card.price}>{s.price}</Fact>
        <Fact label={texts.card.delivery}>{s.delivery}</Fact>
        <Fact label={texts.card.regions}>{s.regions.join(', ')}</Fact>
        <Fact label={texts.card.certificates}>{s.certificates.join(', ')}</Fact>
        <Fact label={texts.card.products}>{s.products.join(', ')}</Fact>
      </div>

      <div className="contacts">
        {s.phones.map((p) => (
          <a key={p} href={`tel:${p}`}>
            <PhoneOutlined /> {formatPhone(p)}
          </a>
        ))}
        {s.emails.map((e) => (
          <a key={e} href={`mailto:${e}`}>
            <MailOutlined /> {e}
          </a>
        ))}
        {s.website && (
          <ExternalLink href={s.website}>
            <GlobalOutlined /> {hostOf(s.website)}
          </ExternalLink>
        )}
        {s.address && (
          <span className="muted">
            <EnvironmentOutlined /> {s.address}
          </span>
        )}
        {s.inn && (
          <span className="muted">
            {texts.card.inn} {s.inn}
          </span>
        )}
      </div>

      {sources.length > 0 && (
        <div className="sources">
          <span>{texts.card.sources}:</span>
          {sources.map((src) => (
            <ExternalLink key={src.url} href={src.url}>
              {texts.sourceKinds[src.kind]}
            </ExternalLink>
          ))}
        </div>
      )}

      <div className="card-actions">
        <SaveControl key={s.saved?.updated_at ?? 'none'} supplier={s} searchId={searchId} />
        <Checkbox checked={compared} onChange={(e) => onCompare(s.id, e.target.checked)}>
          {texts.card.compare}
        </Checkbox>
      </div>
    </article>
  );
}
