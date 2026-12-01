import { DeleteOutlined, DownloadOutlined } from '@ant-design/icons';
import { Link } from '@tanstack/react-router';
import { App, Button, Input, Select, Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useState } from 'react';

import { statusOptions, useEditEntry } from '@/entities/shortlist';
import type { ShortlistItem, ShortlistStatus } from '@/shared/api/client';
import { download, toCSV } from '@/shared/lib/csv';
import { errorMessage } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

import { compareColumns } from './columns';

function NoteCell({ item, onSave }: { item: ShortlistItem; onSave: (note: string) => void }) {
  const [note, setNote] = useState(item.saved?.note ?? '');
  return (
    <Input.TextArea
      aria-label={texts.card.note}
      value={note}
      maxLength={2000}
      autoSize={{ minRows: 1, maxRows: 4 }}
      placeholder={texts.card.notePlaceholder}
      onChange={(e) => setNote(e.target.value)}
      onBlur={() => note.trim() !== (item.saved?.note ?? '') && onSave(note.trim())}
    />
  );
}

function exportRows(items: ShortlistItem[]): string[][] {
  const c = texts.columns;
  const header = [
    c.supplier,
    c.status,
    c.score,
    c.kind,
    c.region,
    c.minOrder,
    c.price,
    c.delivery,
    c.certificates,
    c.contacts,
    texts.card.website,
    texts.card.inn,
    c.note,
    c.search,
  ];
  return [
    header,
    ...items.map((s) => [
      s.name,
      s.saved ? texts.statuses[s.saved.status] : '',
      String(s.score),
      texts.kinds[s.kind],
      texts.card.servesRegion[s.serves_region],
      s.min_order,
      s.price,
      s.delivery,
      s.certificates.join(', '),
      [...s.phones, ...s.emails].join(', '),
      s.website,
      s.inn,
      s.saved?.note ?? '',
      texts.shortlist.fromSearch(s.search.category, s.search.region),
    ]),
  ];
}

/** The saved suppliers side by side: status and note to edit, the terms to compare, a CSV to download. */
export function ShortlistTable({ list }: { list: ShortlistItem[] }) {
  const { message } = App.useApp();
  const edit = useEditEntry();
  const [status, setStatus] = useState<ShortlistStatus | 'all'>('all');
  const items = list.filter((s) => status === 'all' || s.saved?.status === status);
  const onError = (err: unknown) => void message.error(errorMessage(err));

  const columns: ColumnsType<ShortlistItem> = [
    ...compareColumns<ShortlistItem>().slice(0, 1),
    {
      title: texts.columns.status,
      key: 'status',
      width: 190,
      render: (_, s) => (
        <Select
          aria-label={texts.card.status}
          value={s.saved?.status}
          options={statusOptions}
          style={{ width: 170 }}
          onChange={(v) =>
            edit.mutate({ item: s, status: v, note: s.saved?.note ?? '' }, { onError })
          }
        />
      ),
    },
    {
      title: texts.columns.note,
      key: 'note',
      width: 240,
      render: (_, s) => (
        <NoteCell
          key={s.saved?.updated_at}
          item={s}
          onSave={(note) =>
            edit.mutate({ item: s, status: s.saved?.status ?? 'new', note }, { onError })
          }
        />
      ),
    },
    ...compareColumns<ShortlistItem>().slice(1),
    {
      title: texts.columns.search,
      key: 'search',
      width: 180,
      render: (_, s) => (
        <Link to="/searches/$searchId" params={{ searchId: s.search.id }}>
          {texts.shortlist.fromSearch(s.search.category, s.search.region)}
        </Link>
      ),
    },
    {
      key: 'remove',
      width: 56,
      fixed: 'right',
      render: (_, s) => (
        <Button
          type="text"
          danger
          icon={<DeleteOutlined />}
          aria-label={texts.card.remove}
          title={texts.card.remove}
          onClick={() =>
            edit.mutate({ item: s, status: 'new', note: '', remove: true }, { onError })
          }
        />
      ),
    },
  ];

  return (
    <>
      <div className="toolbar">
        <Select
          aria-label={texts.columns.status}
          value={status}
          style={{ minWidth: 200 }}
          options={[{ value: 'all', label: texts.shortlist.filterAll }, ...statusOptions]}
          onChange={setStatus}
        />
        <span className="toolbar-spacer" />
        <Button
          icon={<DownloadOutlined />}
          onClick={() => download(texts.shortlist.exportFile, toCSV(exportRows(items)))}
        >
          {texts.shortlist.export}
        </Button>
      </div>
      <Table
        rowKey="id"
        size="middle"
        columns={columns}
        dataSource={items}
        pagination={false}
        scroll={{ x: 'max-content' }}
      />
    </>
  );
}
