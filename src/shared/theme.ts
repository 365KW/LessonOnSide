import type { ThemeConfig } from 'antd';

export const palette = {
  ink: '#1F2937',
  muted: '#64748B',
  line: '#D7DEE6',
  soft: '#F1F4F7',
  bg: '#EDF1F5',
  forest: '#1F5F99',
  mint: '#4C8FD1',
  coral: '#C8553D',
  success: '#177A4C',
  danger: '#C0392B',
  warning: '#B7791F',
  sky: '#2F7DBF'
};

export const appTheme: ThemeConfig = {
  token: {
    colorPrimary: palette.forest,
    colorInfo: palette.sky,
    colorLink: palette.forest,
    colorSuccess: palette.success,
    colorWarning: palette.warning,
    colorError: palette.danger,
    colorText: palette.ink,
    colorTextSecondary: palette.muted,
    colorBgBase: palette.bg,
    colorBgContainer: '#FFFFFF',
    colorBgLayout: palette.bg,
    colorBorder: palette.line,
    colorBorderSecondary: '#E5EAF0',
    borderRadius: 4,
    borderRadiusLG: 6,
    fontFamily: 'system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif',
    fontSize: 13,
    controlHeight: 32
  },
  components: {
    Button: { borderRadius: 4, controlHeight: 32, primaryShadow: 'none', defaultShadow: 'none', dangerShadow: 'none' },
    Input: { borderRadius: 4, controlHeight: 32 },
    InputNumber: { borderRadius: 4, controlHeight: 32 },
    Select: { borderRadius: 4, controlHeight: 32 },
    Modal: { borderRadiusLG: 8 },
    Card: { borderRadiusLG: 6 },
    Tabs: { itemSelectedColor: palette.forest, inkBarColor: palette.forest },
    Table: { headerBg: palette.soft, borderColor: '#E5EAF0' },
    Tag: { borderRadiusSM: 3 }
  }
};
