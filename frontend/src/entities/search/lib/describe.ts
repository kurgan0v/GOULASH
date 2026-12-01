import type { SearchEvent } from '@/shared/api/client';
import { formatRUB } from '@/shared/lib/money';
import { texts } from '@/shared/texts';

/** One event of the journal in words, with what it cost and how it went. */
export interface Line {
  text: string;
  cost?: number;
  tone: 'ok' | 'bad' | 'warn' | 'info';
}

/** The words of one event of the journal. */
export function describe(ev: SearchEvent): Line {
  const f = texts.feed;
  switch (ev.kind) {
    case 'stage':
      return { text: texts.stages[ev.data.stage], tone: 'info' };
    case 'plan':
      return {
        text:
          f.plan(ev.data.map_queries, ev.data.web_queries) +
          (ev.data.okved?.length ? `. ${f.okved(ev.data.okved)}` : ''),
        cost: ev.data.cost_usd,
        tone: 'info',
      };
    case 'triage':
      return {
        text: f.triage(ev.data.results, ev.data.suppliers, ev.data.directories),
        cost: ev.data.cost_usd,
        tone: 'info',
      };
    case 'registry': {
      const d = ev.data;
      if (d.failed) return { text: f.registryFailed, tone: 'warn' };
      if (d.shown > 0 || d.matched > 0)
        return { text: f.registryShown(d.matched, d.shown), tone: 'ok' };
      return { text: f.registry(d.found), tone: 'info' };
    }
    case 'source': {
      const name = f.sources[ev.data.source];
      return ev.data.failed
        ? { text: f.sourceFailed(name), cost: ev.data.cost_usd, tone: 'warn' }
        : { text: f.source(name, ev.data.found), cost: ev.data.cost_usd, tone: 'info' };
    }
    case 'merged':
      return { text: f.merged(ev.data.found, ev.data.companies, ev.data.kept), tone: 'info' };
    case 'sites':
      return {
        text: f.sites(ev.data.read, ev.data.requested),
        cost: ev.data.cost_usd,
        tone: 'info',
      };
    case 'candidate': {
      const d = ev.data;
      if (d.verdict === 'kept') return { text: f.kept(d.name), cost: d.cost_usd, tone: 'ok' };
      if (d.verdict === 'likely') return { text: f.likely(d.name), cost: d.cost_usd, tone: 'ok' };
      if (d.verdict === 'dropped')
        return { text: f.dropped(d.name, d.reason), cost: d.cost_usd, tone: 'bad' };
      return { text: f.failed(d.name), tone: 'warn' };
    }
    case 'company': {
      const d = ev.data;
      const status =
        d.status === 'not_found'
          ? f.companyNotFound
          : d.status === 'name_mismatch'
            ? f.nameMismatch
            : texts.companyStatus[d.status];
      const how = d.found_by === 'name' ? ` (${f.byName})` : '';
      const revenue =
        d.revenue_year > 0
          ? `, ${texts.card.revenue(formatRUB(d.revenue_rub), d.revenue_year)}`
          : '';
      return {
        text: f.company(d.name, d.inn, status) + revenue + how,
        tone: d.status === 'active' ? 'ok' : 'warn',
      };
    }
    case 'done':
      return { text: f.done(ev.data.suppliers), tone: 'ok' };
    case 'failed':
      return { text: texts.searchErrors[ev.data.code], tone: 'bad' };
  }
}
