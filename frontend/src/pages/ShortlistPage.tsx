import { DeleteOutlined, DownloadOutlined } from '@ant-design/icons';
import { Link } from '@tanstack/react-router';
import { Alert, App, Button, Empty, Input, Select, Skeleton, Table, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useState } from 'react';

import { keys, useShortlist } from '@/entities/queries';
import { api, unwrap, type ShortlistItem, type ShortlistStatus } from '@/shared/api/client';
import { download, toCSV } from '@/shared/lib/csv';
import { errorMessage } from '@/shared/lib/format';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';
import { compareColumns } from '@/widgets/compareColumns';
import { statusOptions } from '@/shared/lib/statuses';
import { useMutation, useQueryClient } from '@tanstack/react-query';

/** Changes an entry from the shortlist page, where the search of the supplier is not loaded. */
function useEdit() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: {
      item: ShortlistItem;
      status: ShortlistStatus;
      note: string;
      remove?: boolean;
    }) => {
      if (v.remove) {
        await unwrap(api.DELETE('/shortlist/{id}', { params: { path: { id: v.item.id } } }));
        return;
      }
      await unwrap(
        api.PUT('/shortlist/{id}', {
          params: { path: { id: v.item.id } },
          body: { status: v.status, note: v.note },
        }),
      );
    },
    onMutate: async (v) => {
      await qc.cancelQueries({ queryKey: keys.shortlist });
      const before = qc.getQueryData<ShortlistItem[]>(keys.shortlist);
      qc.setQueryData<ShortlistItem[]>(keys.shortlist, (list) =>
        v.remove
          ? list?.filter((x) => x.id !== v.item.id)
          : list?.map((x) =>
              x.id === v.item.id && x.saved
                ? { ...x, saved: { ...x.saved, status: v.status, note: v.note } }
                : x,
            ),
      );
      return { before };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.before) qc.setQueryData(keys.shortlist, ctx.before);
    },
    onSettled: (_d, _e, v) => {
      void qc.invalidateQueries({ queryKey: keys.shortlist });
      void qc.invalidateQueries({ queryKey: keys.search(v.item.search.id) });
    },
  });
}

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

export function ShortlistPage() {
  useDocumentTitle(texts.documentTitle.shortlist);
  const { message } = App.useApp();
  const shortlist = useShortlist();
  const edit = useEdit();
  const [status, setStatus] = useState<ShortlistStatus | 'all'>('all');

  if (shortlist.isPending) return <Skeleton active paragraph={{ rows: 6 }} />;
  if (shortlist.isError)
    return <Alert type="error" showIcon title={errorMessage(shortlist.error)} />;

  const items = shortlist.data.filter((s) => status === 'all' || s.saved?.status === status);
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
      <Typography.Title level={2} style={{ marginTop: 0 }}>
        {texts.shortlist.title}
      </Typography.Title>
      <Typography.Paragraph type="secondary">{texts.shortlist.lead}</Typography.Paragraph>
      {shortlist.data.length === 0 ? (
        <Empty description={texts.shortlist.empty}>
          <Link to="/">
            <Button type="primary">{texts.shortlist.toSearch}</Button>
          </Link>
        </Empty>
      ) : (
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
      )}
    </>
  );
}
