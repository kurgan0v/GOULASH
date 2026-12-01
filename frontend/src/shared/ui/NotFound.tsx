import { Link } from '@tanstack/react-router';
import { Button, Result } from 'antd';

import { texts } from '@/shared/texts';

/** The page that is not there, with the way back home. */
export function NotFound() {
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
