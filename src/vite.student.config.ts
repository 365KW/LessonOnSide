import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  root: 'student/ui',
  plugins: [react()],
  // Pre-bundle the lazy-loaded typing deps. Without this Vite discovers
  // pinyin-pro on the first visit to /#/typing, re-optimizes while the page
  // is loading and answers the pending module requests with 504, which shows
  // up as a blank typing page in development.
  optimizeDeps: {
    include: ['pinyin-pro']
  },
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    target: 'es2022',
    rollupOptions: {
      input: {
        main: 'index.html'
      },
      output: {
        manualChunks(id: string) {
          if (!id.includes('node_modules')) return;
          if (id.includes('pinyin-pro')) return 'pinyin';
          if (id.includes('antd') || id.includes('@ant-design') || id.includes('@rc-component')) return 'antd';
          if (id.includes('react')) return 'react';
          return 'vendor';
        }
      }
    }
  }
});
