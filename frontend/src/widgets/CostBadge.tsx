import { DollarOutlined } from '@ant-design/icons';
import { Popover, Tag } from 'antd';

import type { Costs } from '@/shared/api/client';
import { formatUSD } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

/** What a search cost; a click shows it by service and which parts are estimates. */
export function CostBadge({ costs }: { costs: Costs }) {
  const c = texts.costs;
  const rows = [
    { label: c.model, value: costs.model_usd, note: c.exact },
    { label: c.maps, value: costs.maps_usd, note: c.estimate },
    { label: c.web, value: costs.web_usd, note: c.estimate },
  ];
  const content = (
    <table className="cost-table">
      <tbody>
        {rows.map((r) => (
          <tr key={r.label}>
            <td>{r.label}</td>
            <td className="cost-value">{formatUSD(r.value)}</td>
            <td className="cost-note">{r.note}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
  return (
    <Popover title={c.label} content={content} trigger="click">
      <Tag icon={<DollarOutlined />} className="cost-badge" role="button" tabIndex={0}>
        {c.label}: {formatUSD(costs.total_usd)}
      </Tag>
    </Popover>
  );
}
