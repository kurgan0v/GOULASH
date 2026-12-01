import { Link } from '@tanstack/react-router';
import { Button, Empty, Skeleton } from 'antd';

import { useShortlist } from '@/entities/shortlist';
import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';
import { ErrorNotice } from '@/shared/ui/ErrorNotice';
import { ShortlistTable } from '@/widgets/shortlist-table';

export function ShortlistPage() {
  useDocumentTitle(texts.documentTitle.shortlist);
  const shortlist = useShortlist();

  if (shortlist.isPending) return <Skeleton active paragraph={{ rows: 6 }} />;
  if (shortlist.isError) return <ErrorNotice error={shortlist.error} />;

  return (
    <>
      <h1 className="h1">{texts.shortlist.title}</h1>
      <p className="lead">{texts.shortlist.lead}</p>
      <div className="section-tight">
        {shortlist.data.length === 0 ? (
          <Empty description={texts.shortlist.empty}>
            <Link to="/">
              <Button type="primary">{texts.shortlist.toSearch}</Button>
            </Link>
          </Empty>
        ) : (
          <ShortlistTable list={shortlist.data} />
        )}
      </div>
    </>
  );
}
