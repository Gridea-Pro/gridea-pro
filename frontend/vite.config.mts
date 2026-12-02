import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { resolve } from 'path'

export default defineConfig({
  plugins: [
    tailwindcss(),
    vue({
      script: {
        defineModel: true,
        propsDestructure: true,
      },
    }),
  ],
  resolve: {
    alias: {
      '@': resolve(import.meta.dirname, 'src'),
      'wailsjs': resolve(import.meta.dirname, 'src/wailsjs'),
    },
  },
  css: {
    preprocessorOptions: {
      less: {
        javascriptEnabled: true,
      },
    },
  },
  server: {
    port: 5173,
    host: '127.0.0.1',
    strictPort: true,
  },
  build: {
    target: 'es2020',
    cssCodeSplit: true,
    sourcemap: false,
    rolldownOptions: {
      output: {
        // Rolldown 不支持对象形式的 manualChunks；按模块路径分组，含各自的传递依赖
        codeSplitting: {
          groups: [
            { name: 'vendor', test: /[\\/]node_modules[\\/](vue|@vue|vue-router|pinia)[\\/]/ },
            {
              name: 'markdown',
              test: /[\\/]node_modules[\\/](markdown-it|mdurl|uc\.micro|linkify-it|entities|punycode\.js)[\\/]/,
            },
          ],
        },
      },
    },
    chunkSizeWarningLimit: 1000,
  },
  optimizeDeps: {
    include: [
      'vue',
      'vue-router',
      'pinia'
    ],
  }
})
