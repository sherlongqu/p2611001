export type Theme = 'light' | 'dark'

export function initialTheme(): Theme {
  try {
    const saved = localStorage.getItem('nest-theme')
    if (saved === 'light' || saved === 'dark') return saved
  } catch { /* storage unavailable */ }
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme
  document.documentElement.style.colorScheme = theme
  try {
    localStorage.setItem('nest-theme', theme)
  } catch { /* storage unavailable */ }
}
