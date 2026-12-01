import { SafetyCertificateOutlined } from '@ant-design/icons';
import { Tag } from 'antd';

import type { Supplier } from '@/shared/api/client';
import { texts } from '@/shared/texts';

export function RegionTag({ supplier: s }: { supplier: Supplier }) {
  if (s.serves_region === 'yes') return <Tag color="green">{texts.card.servesRegion.yes}</Tag>;
  if (s.serves_region === 'no') return <Tag color="red">{texts.card.servesRegion.no}</Tag>;
  return <Tag>{texts.card.servesRegion.unknown}</Tag>;
}

export function CompanyTag({ supplier: s }: { supplier: Supplier }) {
  const c = s.company;
  if (!c) return null;
  const year = c.registered_at ? new Date(c.registered_at).getFullYear() : null;
  return (
    <Tag color={c.status === 'active' ? 'cyan' : 'red'} icon={<SafetyCertificateOutlined />}>
      {texts.companyStatus[c.status]}
      {year !== null && c.status === 'active' ? `, ${texts.card.registered(year)}` : ''}
    </Tag>
  );
}
