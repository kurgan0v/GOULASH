import { Tag } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { ReactNode } from 'react';

import type { Supplier } from '@/shared/api/client';
import { formatPhone } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

import { ExternalLink } from '@/shared/ui/ExternalLink';
import { CompanyTag, RegionTag } from '@/entities/supplier';

const dash = <span className="fact-empty">—</span>;

function orDash(v: string): ReactNode {
  return v === '' ? dash : v;
}

/** The columns every comparison has; a page adds its own around them. */
export function compareColumns<T extends Supplier>(): ColumnsType<T> {
  return [
    {
      title: texts.columns.supplier,
      key: 'name',
      fixed: 'left',
      width: 200,
      render: (_, s) => (
        <div>
          <b>{s.name}</b>
          <div className="fact-label" style={{ textTransform: 'none' }}>
            {texts.kinds[s.kind]}
          </div>
        </div>
      ),
    },
    {
      title: texts.columns.score,
      dataIndex: 'score',
      width: 80,
      sorter: (a, b) => a.score - b.score,
    },
    {
      title: texts.columns.region,
      key: 'region',
      width: 170,
      render: (_, s) => <RegionTag supplier={s} />,
    },
    {
      title: texts.columns.minOrder,
      key: 'min',
      width: 150,
      render: (_, s) => orDash(s.min_order),
    },
    { title: texts.columns.price, key: 'price', width: 150, render: (_, s) => orDash(s.price) },
    {
      title: texts.columns.delivery,
      key: 'delivery',
      width: 200,
      render: (_, s) => orDash(s.delivery),
    },
    {
      title: texts.columns.certificates,
      key: 'certs',
      width: 180,
      render: (_, s) =>
        s.certificates.length ? s.certificates.map((c) => <Tag key={c}>{c}</Tag>) : dash,
    },
    {
      title: texts.columns.company,
      key: 'company',
      width: 190,
      render: (_, s) => (s.company ? <CompanyTag supplier={s} /> : dash),
    },
    {
      title: texts.columns.rating,
      key: 'rating',
      width: 100,
      render: (_, s) => (s.rating ? `${s.rating.value.toFixed(1)} (${s.rating.reviews})` : dash),
    },
    {
      title: texts.columns.contacts,
      key: 'contacts',
      width: 210,
      render: (_, s) => (
        <div className="compare-contacts">
          {s.phones.slice(0, 2).map((p) => (
            <a key={p} href={`tel:${p}`}>
              {formatPhone(p)}
            </a>
          ))}
          {s.emails.slice(0, 1).map((e) => (
            <a key={e} href={`mailto:${e}`}>
              {e}
            </a>
          ))}
          {s.website && <ExternalLink href={s.website}>{texts.card.website}</ExternalLink>}
        </div>
      ),
    },
  ];
}
