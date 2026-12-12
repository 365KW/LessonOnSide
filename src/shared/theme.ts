import type { ThemeConfig } from 'antd';

export const palette = {
  ink: '#111111',
  muted: '#666666',
  line: '#111111',
  soft: '#F7F7F7',
  bg: '#FFFFFF',
  success: '#2E9E4F',
  danger: '#C0392B',
  warning: '#F6B73C'
};

export const appTheme: ThemeConfig = {
  token: {
    colorPrimary: palette.ink,
    colorInfo: palette.ink,
    colorLink: palette.ink,
    colorSuccess: palette.success,
    colorWarning: palette.warning,
    colorError: palette.danger,
    colorText: palette.ink,
    colorTextSecondary: palette.muted,
    colorBgBase: palette.bg,
    colorBgContainer: palette.bg,
    colorBgLayout: palette.bg,
    colorBorder: palette.line,
    colorBorderSecondary: '#DDDDDD',
    borderRadius: 6,
    fontFamily: '"Inter", system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif',
    fontSize: 14,
    controlHeight: 32
  },
  components: {
    Button: { borderRadius: 6, primaryShadow: 'none', defaultShadow: 'none', dangerShadow: 'none' },
    Input: { borderRadius: 6 },
    InputNumber: { borderRadius: 6 },
    Select: { borderRadius: 6 },
    Modal: { borderRadiusLG: 10 },
    Card: { borderRadiusLG: 10 },
    Tabs: { itemSelectedColor: palette.ink, inkBarColor: palette.ink },
    Table: { headerBg: palette.soft, borderColor: '#DDDDDD' },
    Tag: { borderRadiusSM: 10 }
  }
};
