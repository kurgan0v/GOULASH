import { CheckOutlined } from '@ant-design/icons';
import { Button, Input } from 'antd';
import { useEffect, useRef, useState } from 'react';

import { texts } from '@/shared/texts';

interface Props {
  value: string;
  /** Saves the note; a rejection keeps the text for another try. */
  onSave: (note: string) => Promise<unknown>;
}

/** How long "saved" stays shown after a save. */
const savedShownMs = 2000;

/** A note with an explicit save: the button fades in inside the field once the text changes, Ctrl+Enter saves too, and leaving the field saves a change rather than lose it. */
export function NoteEditor({ value, onSave }: Props) {
  const [note, setNote] = useState(value);
  const [saving, setSaving] = useState(false);
  const [justSaved, setJustSaved] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  const dirty = note.trim() !== value;

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const save = async () => {
    if (!dirty || saving) return;
    setSaving(true);
    try {
      await onSave(note.trim());
      setJustSaved(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setJustSaved(false), savedShownMs);
    } catch {
      // The caller shows the error; the text stays for another try.
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="note-editor">
      <Input.TextArea
        aria-label={texts.card.note}
        placeholder={texts.card.notePlaceholder}
        value={note}
        maxLength={2000}
        autoSize={{ minRows: 1, maxRows: 6 }}
        onChange={(e) => {
          setNote(e.target.value);
          setJustSaved(false);
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) void save();
        }}
        onBlur={() => void save()}
      />
      <span className="note-action" data-shown={dirty || justSaved}>
        {dirty ? (
          <Button
            size="small"
            type="primary"
            loading={saving}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => void save()}
          >
            {texts.card.noteSave}
          </Button>
        ) : (
          <span className="note-saved" role="status">
            <CheckOutlined /> {texts.card.noteSaved}
          </span>
        )}
      </span>
    </div>
  );
}
