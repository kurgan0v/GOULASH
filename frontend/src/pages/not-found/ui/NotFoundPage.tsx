import { useDocumentTitle } from '@/shared/lib/useDocumentTitle';
import { texts } from '@/shared/texts';
import { NotFound } from '@/shared/ui/NotFound';

export function NotFoundPage() {
  useDocumentTitle(texts.documentTitle.notFound);
  return <NotFound />;
}
