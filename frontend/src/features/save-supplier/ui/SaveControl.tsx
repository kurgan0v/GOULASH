import { HeartFilled, HeartOutlined } from '@ant-design/icons';
import { App, Button, Select, Space } from 'antd';

import { statusOptions, useSave, useUnsave } from '@/entities/shortlist';
import type { Supplier } from '@/shared/api/client';
import { errorMessage } from '@/shared/lib/format';
import { texts } from '@/shared/texts';
import { NoteEditor } from '@/shared/ui/NoteEditor';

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
      <NoteEditor
        value={saved.note}
        onSave={(note) =>
          save
            .mutateAsync({ supplier, searchId, status: saved.status, note })
            .catch((err: unknown) => {
              onError(err);
              throw err;
            })
        }
      />
    </div>
  );
}
