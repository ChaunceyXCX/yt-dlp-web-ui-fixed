import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import ViteYaml from '@modyfi/vite-plugin-yaml'
import { defineConfig } from 'vite'

export default defineConfig(() => {
  return {
    plugins: [
      tailwindcss(),
      react(),
      ViteYaml(),
    ],
    base: '',
    build: {
      emptyOutDir: true,
    }
  }
})
