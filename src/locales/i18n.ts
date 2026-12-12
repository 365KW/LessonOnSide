import en from './en.json';
import zhCN from './zh-CN.json';

export type MessageKey = keyof typeof en;

export const LOS_I18N = {
  default: 'zh-CN',
  messages: { en, 'zh-CN': zhCN }
};

export default LOS_I18N;
