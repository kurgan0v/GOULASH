import { useNavigate } from '@tanstack/react-router';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Collapse,
  Drawer,
  Empty,
  Result,
  Select,
  Skeleton,
  Typography,
} from 'antd';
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
      <Typography.Title level={2} style={{ margin: 0 }}>
        {search.category}
      </Typography.Title>
      <Typography.Text type="secondary">{search.region}</Typography.Text>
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

  return (
    <>
      {header}
      <Card className="search-again">
        <SearchForm initial={{ category: search.category, region: search.region }} />
      </Card>
      {history}

      {suppliers.length === 0 ? (
        <Empty description={texts.results.empty} />
      ) : (
        <>
          {search.advice && <AdviceCard advice={search.advice} suppliers={suppliers} />}

          <div className="toolbar">
            <Typography.Text strong>{texts.results.count(visible.length)}</Typography.Text>
            {filterKeys.map((k) => (
              <Checkbox
                key={k}
                checked={filters[k]}
                onChange={(e) => setFilters({ ...filters, [k]: e.target.checked })}
              >
                {texts.results.filters[k]}
              </Checkbox>
            ))}
            <span className="toolbar-spacer" />
            <Select
              aria-label={texts.results.sortLabel}
              value={sort}
              options={sortOptions}
              onChange={setSort}
              style={{ minWidth: 200 }}
            />
            <Button
              type="primary"
              ghost
              disabled={compared.length < 2}
              title={texts.results.compareHint}
              onClick={() => setComparing(true)}
            >
              {texts.results.compare(compared.length)}
            </Button>
          </div>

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
