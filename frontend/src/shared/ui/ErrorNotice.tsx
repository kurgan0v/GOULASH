import { Alert } from 'antd';

import { errorMessage } from '@/shared/lib/format';

/** A failed call in words; the spacing lives on the wrapper, which the styles of the library do not override. */
export function ErrorNotice({ error }: { error: unknown }) {
  return (
    <div className="notice">
      <Alert type="error" showIcon title={errorMessage(error)} />
    </div>
  );
}
