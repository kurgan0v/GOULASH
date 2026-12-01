import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { App as AntApp, ConfigProvider } from 'antd';
import ruRU from 'antd/locale/ru_RU';
import { useState } from 'react';

import { ApiError } from '@/shared/api/client';

import { createAppRouter } from './router';
import { theme } from './theme';

function newQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        // A refused call is not repeated: only a lost connection is worth another try.
        retry: (count, err) => err instanceof ApiError && err.code === 'network' && count < 2,
        refetchOnWindowFocus: false,
      },
    },
  });
}

export function App() {
  const [queryClient] = useState(newQueryClient);
  const [router] = useState(() => createAppRouter());
  return (
    <ConfigProvider theme={theme} locale={ruRU}>
      <AntApp>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </AntApp>
    </ConfigProvider>
  );
}
