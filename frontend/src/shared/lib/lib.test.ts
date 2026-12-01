import { describe, expect, it } from 'vitest';

import { toCSV } from './csv';
import { formatPhone, hostOf, safeUrl } from './format';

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
