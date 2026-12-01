import type { Search, Supplier } from '@/shared/api/client';

export function supplier(over: Partial<Supplier> = {}): Supplier {
  return {
    id: crypto.randomUUID(),
    position: 1,
    score: 50,
    reasons: [],
    name: 'Сыроварня',
    summary: '',
    kind: 'unknown',
    products: [],
    website: '',
    phones: [],
    emails: [],
    address: '',
    inn: '',
    regions: [],
    serves_region: 'unknown',
    min_order: '',
    price: '',
    certificates: [],
    delivery: '',
    rating: null,
    company: null,
    sources: [],
    saved: null,
    ...over,
  };
}

export function search(over: Partial<Search> = {}): Search {
  return {
    id: '11111111-1111-4111-8111-111111111111',
    category: 'Сыр моцарелла',
    region: 'Казань',
    status: 'done',
    stage: 'done',
    found: 10,
    checked: 10,
    error_code: null,
    advice: null,
    created_at: '2026-12-01T12:00:00Z',
    finished_at: '2026-12-01T12:01:30Z',
    ...over,
  };
}
