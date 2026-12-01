import { useNavigate } from '@tanstack/react-router';
import { Alert, Button, Collapse, Drawer, Empty, Result, Select, Skeleton } from 'antd';
import { useMemo, useState } from 'react';

import { useSearchEvents } from '@/entities/events';
import { useSearch, useStartSearch } from '@/entities/queries';
import { SearchForm } from '@/features/SearchForm';
import { ApiError } from '@/shared/api/client';
import { errorMessage } from '@/shared/lib/format';
import { filterAndSort, noFilters, type Filters, type Sort } from '@/shared/lib/suppliers';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';
import { AdviceCard } from '@/widgets/AdviceCard';
import { CompareTable } from '@/widgets/CompareTable';
import { CostBadge } from '@/widgets/CostBadge';
import { RegistryBlock } from '@/widgets/RegistryBlock';
import { SearchFeed } from '@/widgets/SearchFeed';
import { SearchProgress } from '@/widgets/SearchProgress';
import { SupplierCard } from '@/widgets/SupplierCard';
import { NotFoundPage } from './NotFoundPage';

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
  const [compared, setCompared] = useState<string[]>([]);
  const [comparing, setComparing] = useState(false);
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
    if (query.error instanceof ApiError && query.error.code === 'not_found')
      return <NotFoundPage />;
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

  const toggleCompare = (id: string, on: boolean) =>
    setCompared((list) => (on ? [...list, id] : list.filter((x) => x !== id)));
  const comparedSuppliers = suppliers.filter((s) => compared.includes(s.id));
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
  const compareButton = (
    <Button
      disabled={compared.length < 2}
      title={texts.results.compareHint}
      onClick={() => setComparing(true)}
    >
      {texts.results.compare(compared.length)}
    </Button>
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
            {compareButton}
          </div>
          <div className="toolbar desktop-only">{chips}</div>
          <div className="toolbar mobile-only">
            <span className="toolbar-count">{texts.results.count(visible.length)}</span>
            <span className="toolbar-spacer" />
            <Button onClick={() => setSheet(true)}>
              {texts.results.filtersButton(activeFilters)}
            </Button>
            {compared.length > 0 && compareButton}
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
                <SupplierCard
                  key={s.id}
                  supplier={s}
                  searchId={search.id}
                  compared={compared.includes(s.id)}
                  onCompare={toggleCompare}
                />
              ))}
            </div>
          )}

          <RegistryBlock search={search} />

          <Drawer
            title={texts.results.compareTitle}
            open={comparing}
            onClose={() => setComparing(false)}
            size="large"
            placement="bottom"
            styles={{ wrapper: { height: '80vh' } }}
          >
            <CompareTable suppliers={comparedSuppliers} />
          </Drawer>
        </>
      )}
    </>
  );
}
