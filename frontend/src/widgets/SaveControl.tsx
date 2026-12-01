import { HeartFilled, HeartOutlined } from '@ant-design/icons';
import { App, Button, Input, Select, Space } from 'antd';
import { useState } from 'react';

import { useSave, useUnsave } from '@/entities/queries';
import type { Supplier } from '@/shared/api/client';
import { statusOptions } from '@/shared/lib/statuses';
import { errorMessage } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

interface Props {
  supplier: Supplier;
  searchId: string;
}

/** Saving a supplier, its status and its note. Changes show at once and roll back on a refusal. */
export function SaveControl({ supplier, searchId }: Props) {
  const { message } = App.useApp();
  const save = useSave();
  const unsave = useUnsave();
  const saved = supplier.saved;
  const [note, setNote] = useState(saved?.note ?? '');

  const onError = (err: unknown) => void message.error(errorMessage(err));

  if (!saved) {
    return (
      <Button
        icon={<HeartOutlined />}
        onClick={() => save.mutate({ supplier, searchId, status: 'new', note: '' }, { onError })}
      >
        {texts.card.save}
      </Button>
    );
  }
  return (
    <div className="save-control">
      <Space wrap>
        <Button
          icon={<HeartFilled style={{ color: '#e11d48' }} />}
          onClick={() => unsave.mutate({ supplierId: supplier.id, searchId }, { onError })}
          aria-label={texts.card.remove}
          title={texts.card.remove}
        >
          {texts.card.saved}
        </Button>
        <Select
          aria-label={texts.card.status}
          value={saved.status}
          options={statusOptions}
          style={{ minWidth: 180 }}
          onChange={(status) =>
            save.mutate({ supplier, searchId, status, note: saved.note }, { onError })
          }
        />
      </Space>
      <Input.TextArea
        className="save-note"
        aria-label={texts.card.note}
        placeholder={texts.card.notePlaceholder}
        value={note}
        maxLength={2000}
        autoSize={{ minRows: 1, maxRows: 5 }}
        onChange={(e) => setNote(e.target.value)}
        onBlur={() => {
          if (note.trim() !== saved.note) {
            save.mutate(
              { supplier, searchId, status: saved.status, note: note.trim() },
              { onError, onSuccess: () => void message.success(texts.card.noteSaved) },
            );
          }
        }}
      />
    </div>
  );
}
