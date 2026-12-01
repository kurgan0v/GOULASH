import { Table } from 'antd';

import type { Supplier } from '@/shared/api/client';

import { compareColumns } from './compareColumns';

export function CompareTable({ suppliers }: { suppliers: Supplier[] }) {
  return (
    <Table
      rowKey="id"
      size="small"
      columns={compareColumns<Supplier>()}
      dataSource={suppliers}
      pagination={false}
      scroll={{ x: 'max-content' }}
    />
  );
}
