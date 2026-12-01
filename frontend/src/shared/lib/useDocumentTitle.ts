import { useEffect } from 'react';

/** Sets the title of the browser tab while the page is shown. */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = title;
  }, [title]);
}
