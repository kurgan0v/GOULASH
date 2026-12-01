import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { search, supplier } from '@/test/fixtures';
import { mockApi, mockEventSource, renderApp } from '@/test/render';
import { texts } from '@/shared/texts';

let streams: ReturnType<typeof mockEventSource>;

beforeEach(() => {
  streams = mockEventSource();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

const id = search().id;

describe('search page', () => {
  it('shows the progress of a running search and then its suppliers', async () => {
    let polls = 0;
    mockApi((_method, path) => {
      if (path === '/shortlist') return { status: 200, body: { items: [] } };
      if (path === `/searches/${id}`) {
        polls++;
        return polls < 2
          ? {
              status: 200,
              body: {
                search: search({
                  status: 'running',
                  stage: 'analyzing',
                  found: 12,
                  checked: 5,
                  finished_at: null,
                }),
                suppliers: [],
              },
            }
          : {
              status: 200,
              body: {
                search: search({
                  advice: {
                    summary: 'Начните с сыроварни',
                    picks: [{ position: 1, why: 'производитель с ХАССП' }],
                  },
                }),
                suppliers: [
                  supplier({
                    name: 'Сыроварня Казань',
                    min_order: 'от 20 кг',
                    phones: ['+78432000000'],
                  }),
                ],
              },
            };
      }
      return { status: 404, body: { error: 'not_found' } };
    });
    renderApp(`/searches/${id}`);

    expect(
      await screen.findByText(texts.progress.counts(12, 5), { exact: false }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole('heading', { name: 'Сыроварня Казань' }, { timeout: 4000 }),
    ).toBeInTheDocument();
    expect(screen.getByText('от 20 кг')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /\+7 843 200-00-00/ })).toHaveAttribute(
      'href',
      'tel:+78432000000',
    );
    expect(screen.getByText(/производитель с ХАССП/)).toBeInTheDocument();
  });

  it('never turns a dangerous address into a link', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : {
            status: 200,
            body: {
              search: search(),
              suppliers: [
                supplier({
                  name: 'Подозрительный',
                  website: 'javascript:alert(document.cookie)',
                  sources: [{ url: 'javascript:alert(1)', title: 'x', kind: 'web' }],
                }),
              ],
            },
          },
    );
    const { container } = renderApp(`/searches/${id}`);
    await screen.findByRole('heading', { name: 'Подозрительный' });
    for (const a of container.querySelectorAll('a')) {
      expect(a.getAttribute('href') ?? '').not.toMatch(/^javascript:/i);
    }
  });

  it('explains a failed search and offers to repeat it', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : {
            status: 200,
            body: {
              search: search({
                status: 'failed',
                stage: 'failed',
                error_code: 'sources_unavailable',
              }),
              suppliers: [],
            },
          },
    );
    renderApp(`/searches/${id}`);
    expect(await screen.findByText(texts.searchErrors.sources_unavailable)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: texts.retry })).toBeInTheDocument();
  });

  it('takes a save back when the service refuses it', async () => {
    const s = supplier({ name: 'Сыроварня' });
    mockApi((method, path) => {
      if (path === '/shortlist') return { status: 200, body: { items: [] } };
      if (method === 'PUT') return { status: 429, body: { error: 'rate_limited' } };
      return { status: 200, body: { search: search(), suppliers: [s] } };
    });
    renderApp(`/searches/${id}`);
    await userEvent.click(await screen.findByRole('button', { name: new RegExp(texts.card.save) }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: new RegExp(texts.card.save) })).toBeInTheDocument();
    });
    expect(await screen.findByText(texts.errors.rate_limited(null))).toBeInTheDocument();
  });

  it('filters the list', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : {
            status: 200,
            body: {
              search: search(),
              suppliers: [
                supplier({ name: 'Местный', position: 1, serves_region: 'yes' }),
                supplier({ name: 'Далёкий', position: 2, serves_region: 'no' }),
              ],
            },
          },
    );
    renderApp(`/searches/${id}`);
    await screen.findByRole('heading', { name: 'Далёкий' });
    await userEvent.click(screen.getByRole('button', { name: texts.results.filters.inRegion }));
    expect(screen.queryByRole('heading', { name: 'Далёкий' })).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Местный' })).toBeInTheDocument();
  });
});

describe('register block', () => {
  it('lists the companies of the register with a link to their card', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : {
            status: 200,
            body: {
              search: search({
                registry: [
                  {
                    name: 'ООО "АГАТ"',
                    inn: '1655409942',
                    okved: '46.33.1',
                    revenue: { rub: 120_000_000, year: 2025 },
                  },
                ],
              }),
              suppliers: [supplier()],
            },
          },
    );
    renderApp(`/searches/${id}`);
    expect(await screen.findByRole('heading', { name: texts.registry.title })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: texts.registry.card })).toHaveAttribute(
      'href',
      'https://www.rusprofile.ru/search?query=1655409942',
    );
    expect(screen.getByText(/за 2025/)).toBeInTheDocument();
  });
});

describe('search feed', () => {
  const running = () =>
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : {
            status: 200,
            body: {
              search: search({
                status: 'running',
                stage: 'analyzing',
                found: 2,
                checked: 1,
                finished_at: null,
              }),
              suppliers: [],
            },
          },
    );
  const events = [
    {
      id: 1,
      at: '2026-12-01T12:00:00Z',
      kind: 'source',
      data: { source: '2gis', found: 18, failed: false, cost_usd: 0.01 },
    },
    {
      id: 2,
      at: '2026-12-01T12:00:05Z',
      kind: 'candidate',
      data: {
        name: 'Кафе Сырник',
        website: '',
        sources: ['2gis'],
        pages: 0,
        verdict: 'dropped',
        reason: 'кафе, а не поставщик',
        cost_usd: 0.001,
      },
    },
  ];

  it('shows every step of a running search as it arrives', async () => {
    running();
    renderApp(`/searches/${id}`);
    await screen.findByText(texts.progress.title);
    const stream = streams.at(-1);
    expect(stream?.url).toBe(`/api/searches/${id}/events`);
    for (const ev of events) stream?.send(ev);
    expect(await screen.findByText('2ГИС: найдено 18')).toBeInTheDocument();
    expect(screen.getByText('Кафе Сырник — не подходит: кафе, а не поставщик')).toBeInTheDocument();
  });

  it('rebuilds the feed after a reload without duplicates', async () => {
    running();
    const first = renderApp(`/searches/${id}`);
    await screen.findByText(texts.progress.title);
    streams.at(-1)?.send(events[0]);
    first.unmount();

    renderApp(`/searches/${id}`);
    await screen.findByText(texts.progress.title);
    const replay = streams.at(-1);
    for (const ev of [...events, ...events]) replay?.send(ev);
    expect(await screen.findAllByText('2ГИС: найдено 18')).toHaveLength(1);
    expect(screen.getAllByText(/Кафе Сырник/)).toHaveLength(1);
  });

  it('closes the stream when the search is over', async () => {
    running();
    renderApp(`/searches/${id}`);
    await screen.findByText(texts.progress.title);
    const stream = streams.at(-1);
    stream?.end();
    expect(stream?.closed).toBe(true);
  });

  it('shows what a finished search cost', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : { status: 200, body: { search: search(), suppliers: [supplier()] } },
    );
    renderApp(`/searches/${id}`);
    expect(await screen.findByText(/Стоимость поиска: \$0\.076/)).toBeInTheDocument();
  });
});

describe('home page', () => {
  it('types an example into the form', async () => {
    mockApi((_m, path) =>
      path === '/shortlist'
        ? { status: 200, body: { items: [] } }
        : { status: 200, body: { searches: [] } },
    );
    renderApp('/');
    const example = texts.exampleCategories[0];
    await userEvent.click(await screen.findByRole('button', { name: example }));
    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: texts.form.category })).toHaveValue(example);
    });
  });

  it('starts a search and opens it', async () => {
    const calls = mockApi((method, path) => {
      if (path === '/shortlist') return { status: 200, body: { items: [] } };
      if (path === '/searches' && method === 'GET') return { status: 200, body: { searches: [] } };
      if (path === '/searches' && method === 'POST')
        return {
          status: 200,
          body: { search: search({ status: 'running', stage: 'queued', finished_at: null }) },
        };
      return {
        status: 200,
        body: {
          search: search({ status: 'running', stage: 'discovering', finished_at: null }),
          suppliers: [],
        },
      };
    });
    renderApp('/');
    await userEvent.type(
      await screen.findByRole('textbox', { name: texts.form.category }),
      'Сыр моцарелла',
    );
    await userEvent.type(screen.getByRole('combobox', { name: texts.form.region }), 'Казань');
    await userEvent.click(screen.getByRole('button', { name: texts.form.submit }));
    expect(await screen.findByText(texts.progress.title)).toBeInTheDocument();
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
      category: 'Сыр моцарелла',
      region: 'Казань',
    });
  });

  it('tells when the daily budget is spent', async () => {
    mockApi((method, path) => {
      if (path === '/shortlist') return { status: 200, body: { items: [] } };
      if (method === 'POST') return { status: 429, body: { error: 'daily_budget_exhausted' } };
      return { status: 200, body: { searches: [] } };
    });
    renderApp('/');
    await userEvent.type(await screen.findByRole('textbox', { name: texts.form.category }), 'Мука');
    await userEvent.type(screen.getByRole('combobox', { name: texts.form.region }), 'Самара');
    await userEvent.click(screen.getByRole('button', { name: texts.form.submit }));
    expect(await screen.findByText(texts.errors.daily_budget_exhausted)).toBeInTheDocument();
  });
});

describe('shortlist page', () => {
  const item = {
    ...supplier({
      name: 'Сыроварня',
      saved: { status: 'contacted', note: 'Ждём прайс', updated_at: '2026-12-01T12:00:00Z' },
    }),
    search: { id, category: 'Сыр', region: 'Казань' },
  };

  it('lists saved suppliers with their notes', async () => {
    mockApi(() => ({ status: 200, body: { items: [item] } }));
    renderApp('/shortlist');
    expect(await screen.findByRole('heading', { name: 'Сыроварня' })).toBeInTheDocument();
    expect(screen.getByDisplayValue('Ждём прайс')).toBeInTheDocument();
  });

  it('saves a note with its button', async () => {
    const calls = mockApi((method) =>
      method === 'PUT'
        ? {
            status: 200,
            body: {
              saved: {
                status: 'contacted',
                note: 'Прайс получен',
                updated_at: '2026-12-01T13:00:00Z',
              },
            },
          }
        : { status: 200, body: { items: [item] } },
    );
    renderApp('/shortlist');
    const field = await screen.findByDisplayValue('Ждём прайс');
    expect(screen.queryByRole('button', { name: texts.card.noteSave })).not.toBeInTheDocument();
    await userEvent.clear(field);
    await userEvent.type(field, 'Прайс получен');
    await userEvent.click(screen.getByRole('button', { name: texts.card.noteSave }));
    await waitFor(() => {
      expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({
        status: 'contacted',
        note: 'Прайс получен',
      });
    });
  });
});
