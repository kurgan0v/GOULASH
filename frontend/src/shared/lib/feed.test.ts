import { describe as suite, expect, it } from 'vitest';

import { append, type Feed } from '@/entities/events';
import { parseEvent, type SearchEvent } from '@/shared/api/client';
import { texts } from '@/shared/texts';

import { describe } from './feed';

const at = '2026-12-01T12:00:00Z';
const stage = (id: number): SearchEvent => ({
  id,
  at,
  kind: 'stage',
  data: { stage: 'discovering' },
});

suite('append', () => {
  it('skips events it already has, so a replay after a reload does not duplicate', () => {
    let feed: Feed = { events: [], ended: false };
    for (const id of [1, 2, 1, 2, 3, 3]) feed = append(feed, stage(id));
    expect(feed.events.map((e) => e.id)).toEqual([1, 2, 3]);
  });
});

suite('describe', () => {
  it('says why a candidate was dropped', () => {
    const line = describe({
      id: 1,
      at,
      kind: 'candidate',
      data: {
        name: 'Кафе',
        website: '',
        sources: ['2gis'],
        pages: 0,
        verdict: 'dropped',
        reason: 'розничный магазин',
        cost_usd: 0.001,
      },
    });
    expect(line).toEqual({
      text: 'Кафе — не подходит: розничный магазин',
      cost: 0.001,
      tone: 'bad',
    });
  });
  it('names a source that failed', () => {
    const line = describe({
      id: 2,
      at,
      kind: 'source',
      data: { source: 'yandex_maps', found: 0, failed: true, cost_usd: 0.001 },
    });
    expect(line.text).toBe(texts.feed.sourceFailed('Яндекс Карты'));
    expect(line.tone).toBe('warn');
  });
});

suite('an event of an unknown kind', () => {
  it('is skipped instead of breaking the feed', () => {
    expect(
      parseEvent(JSON.stringify({ id: 9, at, kind: 'directory', data: { name: 'x' } })),
    ).toBeNull();
  });
});

suite('a company event', () => {
  it('names the revenue and that the company was found by its name', () => {
    const line = describe({
      id: 3,
      at,
      kind: 'company',
      data: {
        name: 'Молочный двор',
        inn: '7736207543',
        status: 'active',
        found_by: 'name',
        revenue_rub: 75_897_000,
        revenue_year: 2025,
      },
    });
    expect(line.text).toContain('за 2025');
    expect(line.text).toContain(texts.feed.byName);
  });
});
