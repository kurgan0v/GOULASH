import { describe, expect, it } from 'vitest';

import { supplier } from '@/test/fixtures';

import { toCSV } from './csv';
import { formatPhone, hostOf, safeUrl } from './format';
import { completeness, filterAndSort, noFilters } from './suppliers';

describe('safeUrl', () => {
  it('keeps web links', () => {
    expect(safeUrl('https://syr-kazan.ru/contacts')).toBe('https://syr-kazan.ru/contacts');
  });
  it('refuses links that run code or are not links', () => {
    for (const bad of [
      'javascript:alert(1)',
      'JaVaScRiPt:alert(1)',
      'data:text/html,x',
      'vbscript:x',
      'not a url',
      '',
    ]) {
      expect(safeUrl(bad)).toBeNull();
    }
  });
});

describe('format', () => {
  it('formats a Russian phone', () => {
    expect(formatPhone('+78432000000')).toBe('+7 843 200-00-00');
    expect(formatPhone('12345')).toBe('12345');
  });
  it('shows a host without www', () => {
    expect(hostOf('https://www.syr.ru/a')).toBe('syr.ru');
  });
});

describe('toCSV', () => {
  it('neutralises cells that look like formulas', () => {
    const csv = toCSV([['=HYPERLINK("http://evil")', '+7 843', '-1', '@SUM(A1)', 'ок']]);
    expect(csv).toContain(`"'=HYPERLINK(""http://evil"")"`);
    expect(csv).toContain(`'+7 843;'-1;'@SUM(A1);ок`);
  });
  it('quotes separators and starts with a BOM for Excel', () => {
    const csv = toCSV([['ООО "Сыр"; опт', 'строка\nдве']]);
    expect(csv.startsWith('﻿')).toBe(true);
    expect(csv).toContain('"ООО ""Сыр""; опт";"строка\nдве"');
  });
});

describe('filterAndSort', () => {
  const inRegion = supplier({
    name: 'Б',
    position: 2,
    serves_region: 'yes',
    phones: ['+78432000000'],
  });
  const far = supplier({
    name: 'А',
    position: 1,
    serves_region: 'no',
    certificates: ['ХАССП'],
    price: 'от 400 ₽',
  });
  const list = [inRegion, far];

  it('keeps those that pass every filter', () => {
    expect(filterAndSort(list, { ...noFilters, inRegion: true }, 'score')).toEqual([inRegion]);
    expect(
      filterAndSort(list, { ...noFilters, withCertificates: true, withPrice: true }, 'score'),
    ).toEqual([far]);
    expect(
      filterAndSort(list, { ...noFilters, withPhone: true, withPrice: true }, 'score'),
    ).toEqual([]);
  });
  it('sorts by ranking, completeness or name', () => {
    expect(filterAndSort(list, noFilters, 'score').map((s) => s.name)).toEqual(['А', 'Б']);
    expect(filterAndSort(list, noFilters, 'name').map((s) => s.name)).toEqual(['А', 'Б']);
    expect(completeness(far)).toBe(3);
    expect(filterAndSort(list, noFilters, 'completeness').map((s) => s.name)).toEqual(['А', 'Б']);
  });
  it('does not change the list it was given', () => {
    filterAndSort(list, noFilters, 'name');
    expect(list).toEqual([inRegion, far]);
  });
});
