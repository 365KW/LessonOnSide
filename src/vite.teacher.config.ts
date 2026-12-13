import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  root: 'teacher/ui',
  plugins: [react()],
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    target: 'es2022',
    rollupOptions: {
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
