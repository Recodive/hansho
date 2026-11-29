export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  ssr: false,
  telemetry: false,
  devtools: { enabled: false },
  buildId: 'admin', // stable entry names across builds
  spaLoadingTemplate: false, // the default loader carries inline style
  features: { inlineStyles: false },
  experimental: { appManifest: false, entryImportMap: false }, // no builds/latest.json polling, no inline importmap
  app: {
    baseURL: '/admin/',
    head: {
      title: 'Hub admin',
      htmlAttrs: { lang: 'en' },
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        { name: 'robots', content: 'noindex' },
        { name: 'color-scheme', content: 'dark light' },
        { name: 'theme-color', content: '#14141A' },
      ],
      link: [
        { rel: 'icon', href: '/favicon.ico', sizes: '32x32' },
        { rel: 'icon', href: '/_hub/favicon.svg', type: 'image/svg+xml' },
        { rel: 'apple-touch-icon', href: '/_hub/apple-touch-icon.png' }, // the old layout's three links
      ],
      noscript: [{ textContent: 'The hub admin needs JavaScript.' }],
    },
  },
  typescript: { tsConfig: { include: ['../test/contract/**/*'] } }, // pnpm typecheck also checks the golden-file types
  modules: ['reka-ui/nuxt'],
  css: ['~/assets/main.css'],
  sourcemap: { client: false },
  nitro: {
    prerender: { crawlLinks: false, routes: ['/'] },
    devProxy: { '/admin/api': { target: 'http://127.0.0.1:8090/admin/api', changeOrigin: false } },
  },
})
