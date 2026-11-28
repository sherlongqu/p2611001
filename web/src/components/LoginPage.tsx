import { useState } from 'react'
import {
  ArrowRight,
  Eye,
  EyeOff,
  Fingerprint,
  LockKeyhole,
  Moon,
  ShieldCheck,
  Sun,
  UserRound,
} from 'lucide-react'
import { BrandMark } from './BrandMark'
import type { Theme } from '../lib/theme'

export function LoginPage({
  theme,
  onToggleTheme,
  onLogin,
}: {
  theme: Theme
  onToggleTheme: () => void
  onLogin: (username: string, password: string) => Promise<{ ok: boolean; error?: string }>
}) {
  const [username, setUsername] = useState(() => localStorage.getItem('nest-username') || '')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const submit = async () => {
    if (busy) return
    if (!username.trim() || !password) {
      setError('Please enter your username and password')
      return
    }
    setBusy(true)
    setError('')
    const result = await onLogin(username.trim(), password)
    if (!result.ok) {
      setError(result.error || 'Sign in failed')
      setBusy(false)
    }
  }

  return (
    <div className="login-shell">
      <div className="login-orbit login-orbit--one" />
      <div className="login-orbit login-orbit--two" />
      <div className="login-frame">
        <aside className="login-story">
          <div className="login-story__top">
            <div className="brand brand--login">
              <BrandMark size={34} />
              <div className="brand-copy">
                <span className="brand-name">p2611001</span>
              </div>
            </div>
            <span className="login-private"><LockKeyhole size={11} /> Private Space</span>
          </div>

          <div className="login-story__copy">
            <span className="login-overline">Self-Hosted · Single User</span>
            <h1>Tasks, lists, workflows<br />& attachments.</h1>
            <p>Nested task groups, branching workflows, file previews, reminders, and recurring tasks stored locally.</p>
          </div>

          <div className="login-story__foot">
            <ShieldCheck size={13} />
            <span>Self-hosted · Session protected</span>
          </div>
        </aside>

        <main className="login-main">
          <div className="login-main__top">
            <div className="login-mobile-brand">
              <BrandMark size={28} /><span>p2611001</span>
            </div>
            <button className="theme-toggle theme-toggle--login" onClick={onToggleTheme} aria-label="Toggle theme">
              {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
              <span>{theme === 'dark' ? 'Light' : 'Dark'}</span>
            </button>
          </div>

          <div className="login-form-wrap">
            <span className="login-kicker"><Fingerprint size={14} /> Authentication</span>
            <h2>Welcome back</h2>
            <p className="login-subtitle">Sign in with your server account.</p>

            <form
              className="login-form"
              onSubmit={e => { e.preventDefault(); void submit() }}
            >
              <label className="login-field">
                <span>Username</span>
                <div className="login-input">
                  <UserRound size={16} />
                  <input
                    autoFocus
                    autoComplete="username"
                    value={username}
                    onChange={e => setUsername(e.target.value)}
                    placeholder="Your username"
                    spellCheck={false}
                  />
                </div>
              </label>
              <label className="login-field">
                <span>Password</span>
                <div className="login-input">
                  <LockKeyhole size={16} />
                  <input
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="current-password"
                    value={password}
                    onChange={e => setPassword(e.target.value)}
                    placeholder="Enter password"
                  />
                  <button type="button" onClick={() => setShowPassword(v => !v)} aria-label={showPassword ? 'Hide password' : 'Show password'}>
                    {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                  </button>
                </div>
              </label>

              {error && <div className="login-error">{error}</div>}

              <button className="login-submit" type="submit" disabled={busy}>
                <span>{busy ? 'Signing in…' : 'Enter p2611001'}</span>
                <ArrowRight size={17} />
              </button>
            </form>

            <div className="login-security">
              <ShieldCheck size={13} />
              <span>Protected by HttpOnly session · Rate-limited after failed attempts</span>
            </div>
          </div>

          <footer className="login-footer">
            <span>p2611001 · 1.1</span>
            <span>Data stored locally on this device</span>
          </footer>
        </main>
      </div>
    </div>
  )
}
