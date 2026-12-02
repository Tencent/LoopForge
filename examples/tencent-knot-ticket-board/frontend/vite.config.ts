import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// base: './' → 构建产物资源为相对路径，可放在任意子路径托管（契约 §7）
export default defineConfig({
  base: './',
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
