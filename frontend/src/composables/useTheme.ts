import { computed, ref } from 'vue'

const stored = typeof window !== 'undefined' ? window.localStorage.getItem('pve-manage-theme') : null
const theme = ref<'light' | 'dark'>(
  stored === 'dark' || stored === 'light'
    ? stored
    : typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
      ? 'dark'
      : 'light',
)

function applyTheme(value: 'light' | 'dark') {
  theme.value = value
  document.documentElement.classList.toggle('dark', value === 'dark')
  document.documentElement.style.colorScheme = value
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', value === 'dark' ? '#111111' : '#fafafa')
  window.localStorage.setItem('pve-manage-theme', value)
}

export function useTheme() {
  const isDark = computed(() => theme.value === 'dark')
  function toggleTheme() {
    applyTheme(isDark.value ? 'light' : 'dark')
  }
  return { theme, isDark, toggleTheme }
}
