import type { ShortlistStatus } from '@/shared/api/client';
import { texts } from '@/shared/texts';

/** The states of a shortlist entry as options of a select. */
export const statusOptions = (Object.keys(texts.statuses) as ShortlistStatus[]).map((value) => ({
  value,
  label: texts.statuses[value],
}));
