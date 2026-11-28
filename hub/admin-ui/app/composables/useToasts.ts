// One app-wide list of toasts, rendered in app.vue with Reka Toast. A toast confirms what a control already shows beside itself,
// so it is only announced (to screen readers); an 'error' toast is shown, marked "!".
export interface ToastMessage { id: string; title: string; description?: string; kind?: 'error' }

export function useToasts() {
  const toasts = useState<ToastMessage[]>('toasts', () => [])
  function push(title: string, description?: string, kind?: 'error') {
    // Keep the newest few; older ones are dropped only when more than three are on screen.
    toasts.value = [...toasts.value.slice(-2), { id: crypto.randomUUID(), title, description, kind }]
  }
  function remove(id: string) {
    toasts.value = toasts.value.filter(t => t.id !== id)
  }
  return { toasts, push, remove }
}
