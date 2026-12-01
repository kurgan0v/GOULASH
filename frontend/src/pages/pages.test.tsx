import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { search, supplier } from '@/test/fixtures';
import { mockApi, renderApp } from '@/test/render';
import { texts } from '@/shared/texts';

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

    expect(await screen.findByText(texts.progress.counts(12, 5))).toBeInTheDocument();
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
    await userEvent.click(screen.getByRole('checkbox', { name: texts.results.filters.inRegion }));
    expect(screen.queryByRole('heading', { name: 'Далёкий' })).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Местный' })).toBeInTheDocument();
  });
});

describe('home page', () => {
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
  it('lists saved suppliers with their notes', async () => {
    const item = {
      ...supplier({
        name: 'Сыроварня',
        saved: { status: 'contacted', note: 'Ждём прайс', updated_at: '2026-12-01T12:00:00Z' },
      }),
      search: { id, category: 'Сыр', region: 'Казань' },
    };
    mockApi(() => ({ status: 200, body: { items: [item] } }));
    renderApp('/shortlist');
    const table = await screen.findByRole('table');
    expect(within(table).getByText('Сыроварня')).toBeInTheDocument();
    expect(within(table).getByDisplayValue('Ждём прайс')).toBeInTheDocument();
  });
});
