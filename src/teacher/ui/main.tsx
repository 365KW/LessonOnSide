import { App as AntApp, ConfigProvider } from 'antd';
import enUS from 'antd/locale/en_US';
import zhCN from 'antd/locale/zh_CN';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { HashRouter } from 'react-router-dom';
import { I18nProvider, useI18n } from '../../shared/i18n';
import { appTheme } from '../../shared/theme';
import App from './App';
import { initApiBase } from './api';
import './styles.css';

function Root() {
  const { lang } = useI18n();
  return (
    <ConfigProvider theme={appTheme} locale={lang === 'zh-CN' ? zhCN : enUS}>
      <AntApp>
        <HashRouter>
          <App />
        </HashRouter>
      </AntApp>
    </ConfigProvider>
  );
}

initApiBase().finally(() => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <I18nProvider>
        <Root />
      </I18nProvider>
    </StrictMode>
  );
});
