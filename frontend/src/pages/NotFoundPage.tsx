import { Link } from '@tanstack/react-router';
import { Button, Result } from 'antd';

import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';

export function NotFoundPage() {
  useDocumentTitle(texts.documentTitle.notFound);
  return (
    <Result
      status="404"
      title={texts.notFound.title}
      extra={
        <Link to="/">
          <Button type="primary">{texts.notFound.back}</Button>
        </Link>
      }
    />
  );
}
