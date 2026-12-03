import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const repositoryRoot = fileURLToPath(new URL('../', import.meta.url))
  const env = loadEnv(mode, repositoryRoot, 'API_PROXY_TARGET')
  const proxy = {
    '/api': env.API_PROXY_TARGET || 'http://127.0.0.1:8080',
  }

  return {
    plugins: [react(), tailwindcss()],
    server: { host: '127.0.0.1', strictPort: true, proxy },
    preview: { host: '127.0.0.1', proxy },
  }
})
