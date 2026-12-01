import {
  EnvironmentOutlined,
  GlobalOutlined,
  MailOutlined,
  PhoneOutlined,
  StarFilled,
} from '@ant-design/icons';
import { Card, Checkbox, Tag, Tooltip, Typography } from 'antd';
import type { ReactNode } from 'react';

import type { Supplier } from '@/shared/api/client';
import { formatPhone, hostOf } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

import { ExternalLink } from './ExternalLink';
import { SaveControl } from './SaveControl';
import { CompanyTag, RegionTag } from './tags';
import { ScoreBadge } from './ScoreBadge';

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

export function SupplierCard({ supplier: s, searchId, compared, onCompare }: Props) {
  return (
    <Card id={`supplier-${s.position}`} className="supplier-card">
      <div className="card-head">
        <ScoreBadge supplier={s} />
        <div className="card-title">
          <Typography.Title level={4} style={{ margin: 0 }}>
            {s.name}
          </Typography.Title>
          <div className="tags">
            <Tag color={s.kind === 'manufacturer' ? 'geekblue' : undefined}>
              {texts.kinds[s.kind]}
            </Tag>
            {s.category_fit === 'likely' && (
              <Tooltip title={texts.card.likelyHint}>
                <Tag color="gold">{texts.card.likely}</Tag>
              </Tooltip>
            )}
            <RegionTag supplier={s} />
            <CompanyTag supplier={s} />
            {s.rating && (
              <Tag icon={<StarFilled style={{ color: '#f59e0b' }} />}>
                {texts.card.rating(
                  s.rating.value,
                  s.rating.reviews,
                  texts.ratingSources[s.rating.source],
                )}
              </Tag>
            )}
          </div>
        </div>
        <Checkbox checked={compared} onChange={(e) => onCompare(s.id, e.target.checked)}>
          {texts.card.compare}
        </Checkbox>
      </div>

      {s.summary && (
        <Typography.Paragraph style={{ margin: '12px 0 0' }}>{s.summary}</Typography.Paragraph>
      )}

      <div className="facts">
        <Fact label={texts.card.minOrder}>{s.min_order}</Fact>
        <Fact label={texts.card.price}>{s.price}</Fact>
        <Fact label={texts.card.delivery}>{s.delivery}</Fact>
        <Fact label={texts.card.regions}>{s.regions.join(', ')}</Fact>
        <Fact label={texts.card.certificates}>
          {s.certificates.length > 0 &&
            s.certificates.map((c) => (
              <Tag key={c} color="green">
                {c}
              </Tag>
            ))}
        </Fact>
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
          <span>
            <EnvironmentOutlined /> {s.address}
          </span>
        )}
        {s.inn && (
          <span>
            {texts.card.inn} {s.inn}
          </span>
        )}
      </div>

      {s.sources.length > 0 && (
        <div className="sources">
          <span className="fact-label">{texts.card.sources}:</span>
          {s.sources.map((src) => (
            <ExternalLink key={src.url} href={src.url}>
              {texts.sourceKinds[src.kind]}
            </ExternalLink>
          ))}
        </div>
      )}

      <div className="card-actions">
        <SaveControl key={s.saved?.updated_at ?? 'none'} supplier={s} searchId={searchId} />
      </div>
    </Card>
  );
}
