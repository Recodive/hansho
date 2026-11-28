// Loads the session once. Signed out goes to /login?next=; a signed-in visit to /login goes to /.
export default defineNuxtRouteMiddleware(async (to) => {
  const session = useSession()
  if (!session.value) await loadSession()
  if (to.path === '/login') return session.value ? navigateTo('/') : undefined
  if (!session.value) return navigateTo({ path: '/login', query: to.fullPath === '/' ? {} : { next: to.fullPath } })
})
