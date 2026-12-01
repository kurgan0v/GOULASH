import type { ThemeConfig } from 'antd';

/** The look of the product: dark header, light working area, a cyan accent of the brand. */
export const theme: ThemeConfig = {
  token: {
    colorPrimary: '#0e7490',
    colorLink: '#0e7490',
    colorSuccess: '#15803d',
    colorWarning: '#b45309',
    colorError: '#b91c1c',
    borderRadius: 10,
    fontFamily:
      "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif",
    colorBgLayout: '#f4f6f8',
  },
  components: {
    Card: { paddingLG: 20 },
  },
};
