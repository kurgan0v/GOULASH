import {
  DeleteOutlined,
  DownloadOutlined,
  GlobalOutlined,
  MailOutlined,
  PhoneOutlined,
} from '@ant-design/icons';
import { Link } from '@tanstack/react-router';
import { App, Button, Select } from 'antd';
import type { ReactNode } from 'react';
import { useState } from 'react';

import { statusOptions, useEditEntry } from '@/entities/shortlist';
import { CompanyFact, RegionTag } from '@/entities/supplier';
import type { ShortlistItem, ShortlistStatus } from '@/shared/api/client';
import { download, toCSV } from '@/shared/lib/csv';
import { errorMessage, formatPhone, hostOf } from '@/shared/lib/format';
import { texts } from '@/shared/texts';
import { ExternalLink } from '@/shared/ui/ExternalLink';
import { NoteEditor } from '@/shared/ui/NoteEditor';

function Fact({ label, children }: { label: string; children: ReactNode }) {
  const empty = children === '' || children === null || children === false;
  return (
    <div>
      <div className="fact-label">{label}</div>
      <div className={empty ? 'fact-value fact-empty' : 'fact-value'}>
        {empty ? texts.card.noData : children}
      </div>
    </div>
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

/** The saved suppliers as tiles with the same grid of terms, so they compare at a glance; status and note edit in place. */
export function ShortlistTable({ list }: { list: ShortlistItem[] }) {
  const { message } = App.useApp();
  const edit = useEditEntry();
  const [status, setStatus] = useState<ShortlistStatus | 'all'>('all');
  const items = list.filter((s) => status === 'all' || s.saved?.status === status);
  const onError = (err: unknown) => void message.error(errorMessage(err));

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
      <div className="supplier-list">
        {items.map((s) => (
          <article key={s.id} className="supplier-card shortlist-card">
            <div className="shortlist-head">
              <div className="card-title">
                <h3>{s.name}</h3>
                <div className="tags">
                  <span className="pill pill-score">
                    {texts.columns.score}: {s.score}
                  </span>
                  <span className={s.kind === 'manufacturer' ? 'pill pill-dark' : 'pill'}>
                    {texts.kinds[s.kind]}
                  </span>
                  <Link
                    to="/searches/$searchId"
                    params={{ searchId: s.search.id }}
                    className="pill pill-link"
                  >
                    {texts.shortlist.fromSearch(s.search.category, s.search.region)}
                  </Link>
                </div>
              </div>
              <div className="shortlist-actions">
                <Select
                  aria-label={texts.card.status}
                  value={s.saved?.status}
                  options={statusOptions}
                  style={{ width: 190 }}
                  onChange={(v) =>
                    edit.mutate({ item: s, status: v, note: s.saved?.note ?? '' }, { onError })
                  }
                />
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
              </div>
            </div>

            <div className="facts facts-wide">
              <Fact label={texts.card.minOrder}>{s.min_order}</Fact>
              <Fact label={texts.card.price}>{s.price}</Fact>
              <Fact label={texts.card.delivery}>{s.delivery}</Fact>
              <Fact label={texts.card.certificates}>{s.certificates.join(', ')}</Fact>
              <Fact label={texts.columns.region}>
                <RegionTag supplier={s} />
              </Fact>
              <Fact label={texts.columns.company}>{s.company && <CompanyFact supplier={s} />}</Fact>
            </div>

            <div className="contacts">
              {s.phones.slice(0, 2).map((p) => (
                <a key={p} href={`tel:${p}`}>
                  <PhoneOutlined /> {formatPhone(p)}
                </a>
              ))}
              {s.emails.slice(0, 1).map((e) => (
                <a key={e} href={`mailto:${e}`}>
                  <MailOutlined /> {e}
                </a>
              ))}
              {s.website && (
                <ExternalLink href={s.website}>
                  <GlobalOutlined /> {hostOf(s.website)}
                </ExternalLink>
              )}
            </div>

            <NoteEditor
              value={s.saved?.note ?? ''}
              onSave={(note) =>
                edit
                  .mutateAsync({ item: s, status: s.saved?.status ?? 'new', note })
                  .catch((err: unknown) => {
                    onError(err);
                    throw err;
                  })
              }
            />
          </article>
        ))}
      </div>
    </>
  );
}
