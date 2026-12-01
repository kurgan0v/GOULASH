import { describe, expect, it } from 'vitest';

import { supplier } from '@/test/fixtures';

import { completeness, filterAndSort, noFilters } from './filters';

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
