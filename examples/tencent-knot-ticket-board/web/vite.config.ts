import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// VITE_* 仅在构建期注入；切 API 地址需重新 build（见 README）。
export default defineConfig({
  plugins: [vue()],
  base: './',
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:3000',
        changeOrigin: true,
      },
    },
  },
})
