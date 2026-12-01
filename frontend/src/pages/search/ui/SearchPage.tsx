import { useNavigate } from '@tanstack/react-router';
import { Alert, Button, Collapse, Drawer, Empty, Result, Select, Skeleton } from 'antd';
import { useMemo, useState } from 'react';

import {
  CostBadge,
  SearchFeed,
  useSearch,
  useSearchEvents,
  useStartSearch,
} from '@/entities/search';
import { filterAndSort, noFilters, type Filters, type Sort } from '@/entities/supplier';
import { SearchForm } from '@/features/search-form';
import { ApiError } from '@/shared/api/client';
import { errorMessage } from '@/shared/lib/format';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';
import { NotFound } from '@/shared/ui/NotFound';
import { AdviceCard } from '@/widgets/advice';
import { RegistryBlock } from '@/widgets/registry';
import { SearchProgress } from '@/widgets/search-progress';
import { SupplierCard } from '@/widgets/supplier-card';

const filterKeys = Object.keys(noFilters) as (keyof Filters)[];
const sortOptions = (Object.keys(texts.results.sort) as Sort[]).map((value) => ({
  value,
  label: texts.results.sort[value],
}));

export function SearchPage({ searchId }: { searchId: string }) {
  const query = useSearch(searchId);
  const feed = useSearchEvents(searchId);
  const retry = useStartSearch();
  const navigate = useNavigate();
  const [filters, setFilters] = useState<Filters>(noFilters);
  const [sort, setSort] = useState<Sort>('score');
  const [sheet, setSheet] = useState(false);

  const data = query.data;
  useDocumentTitle(
    data ? texts.documentTitle.search(data.search.category) : texts.documentTitle.home,
  );
  const visible = useMemo(
    () => (data ? filterAndSort(data.suppliers, filters, sort) : []),
    [data, filters, sort],
  );

  if (query.isPending) return <Skeleton active paragraph={{ rows: 8 }} />;
  if (query.isError) {
    if (query.error instanceof ApiError && query.error.code === 'not_found') return <NotFound />;
    return <Alert type="error" showIcon title={errorMessage(query.error)} />;
  }

  const { search, suppliers } = query.data;
  const header = (
    <div className="search-header">
      <h1 className="h1">{search.category}</h1>
      <span className="region">{search.region}</span>
      {search.status !== 'running' && search.costs.total_usd > 0 && (
        <CostBadge costs={search.costs} />
      )}
    </div>
  );
  const history = (
    <Collapse
      className="feed-card"
      items={[
        {
          key: 'feed',
          label: texts.feed.show(feed.events.length),
          children: <SearchFeed events={feed.events} live={false} />,
        },
      ]}
    />
  );

  if (search.status === 'running') {
    return (
      <>
        {header}
        <SearchProgress search={search} events={feed.events} />
      </>
    );
  }

  if (search.status === 'failed') {
    const code = search.error_code ?? 'internal';
    return (
      <>
        {header}
        <Result
          status="warning"
          title={texts.searchErrors[code]}
          extra={
            <Button
              type="primary"
              loading={retry.isPending}
              onClick={() =>
                retry.mutate(
                  { category: search.category, region: search.region },
                  {
                    onSuccess: (next) =>
                      void navigate({ to: '/searches/$searchId', params: { searchId: next.id } }),
                  },
                )
              }
            >
              {texts.retry}
            </Button>
          }
        />
        {retry.isError && <Alert type="error" showIcon title={errorMessage(retry.error)} />}
        {history}
      </>
    );
  }

  const activeFilters = filterKeys.filter((k) => filters[k]).length;
  const chips = filterKeys.map((k) => (
    <button
      key={k}
      type="button"
      className="chip"
      aria-pressed={filters[k]}
      onClick={() => setFilters({ ...filters, [k]: !filters[k] })}
    >
      {texts.results.filters[k]}
    </button>
  ));
  const sortSelect = (
    <Select
      aria-label={texts.results.sortLabel}
      value={sort}
      options={sortOptions}
      onChange={setSort}
      style={{ minWidth: 220, width: '100%', maxWidth: 260 }}
    />
  );

  return (
    <>
      {header}
      <div className="search-again">
        <SearchForm initial={{ category: search.category, region: search.region }} />
      </div>
      {history}

      {suppliers.length === 0 ? (
        <Empty description={texts.results.empty} />
      ) : (
        <>
          {search.advice && <AdviceCard advice={search.advice} suppliers={suppliers} />}

          <div className="toolbar desktop-only">
            <span className="toolbar-count">{texts.results.count(visible.length)}</span>
            <span className="toolbar-spacer" />
            {sortSelect}
          </div>
          <div className="toolbar desktop-only">{chips}</div>
          <div className="toolbar mobile-only">
            <span className="toolbar-count">{texts.results.count(visible.length)}</span>
            <span className="toolbar-spacer" />
            <Button onClick={() => setSheet(true)}>
              {texts.results.filtersButton(activeFilters)}
            </Button>
          </div>
          <Drawer
            className="sheet"
            title={texts.results.filtersTitle}
            open={sheet}
            onClose={() => setSheet(false)}
            placement="bottom"
            size="auto"
            footer={
              <div className="sheet-actions">
                <Button size="large" onClick={() => setFilters(noFilters)}>
                  {texts.results.resetFilters}
                </Button>
                <Button size="large" type="primary" onClick={() => setSheet(false)}>
                  {texts.results.show(visible.length)}
                </Button>
              </div>
            }
          >
            <div className="sheet-chips">{chips}</div>
            {sortSelect}
          </Drawer>

          {visible.length === 0 ? (
            <Empty description={texts.results.filteredEmpty}>
              <Button onClick={() => setFilters(noFilters)}>{texts.results.resetFilters}</Button>
            </Empty>
          ) : (
            <div className="supplier-list">
              {visible.map((s) => (
                <SupplierCard key={s.id} supplier={s} searchId={search.id} />
              ))}
            </div>
          )}

          <RegistryBlock search={search} />
        </>
      )}
    </>
  );
}
