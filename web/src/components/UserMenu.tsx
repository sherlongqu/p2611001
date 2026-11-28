import { useEffect } from 'react'
import { FolderKanban, KeyRound, LogOut, Moon, Sun, X } from 'lucide-react'
import type { AuthUser } from '../types'
import type { Theme } from '../lib/theme'

export function UserMenu({
  open,
  user,
  theme,
  onClose,
  onToggleTheme,
  onGroupManager,
  onPassword,
  onLogout,
}: {
  open: boolean
  user: AuthUser
  theme: Theme
  onClose: () => void
  onToggleTheme: () => void
  onGroupManager: () => void
  onPassword: () => void
  onLogout: () => void
}) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open, onClose])

  if (!open) return null
  return (
    <>
      <div className="popover-backdrop" onClick={onClose} />
      <div className="user-menu">
        <header className="user-menu__head">
          <div className="user-menu__avatar">{user.username.slice(0, 1).toUpperCase()}</div>
          <div>
            <strong>{user.username}</strong>
            <span>Local account · Signed in</span>
          </div>
          <button onClick={onClose} aria-label="Close"><X size={15} /></button>
        </header>
        <div className="user-menu__body">
          <button onClick={() => { onClose(); onGroupManager() }}>
            <span className="user-menu__icon"><FolderKanban size={16} /></span>
            <span>Manage Groups</span>
          </button>
          <button onClick={() => { onToggleTheme(); onClose() }}>
            <span className="user-menu__icon">{theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}</span>
            <span>{theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}</span>
            <i className={`theme-switch ${theme === 'dark' ? 'is-on' : ''}`}><b /></i>
          </button>
          <button onClick={() => { onClose(); onPassword() }}>
            <span className="user-menu__icon"><KeyRound size={16} /></span>
            <span>Change Password</span>
          </button>
        </div>
        <div className="user-menu__foot">
          <button className="user-menu__logout" onClick={onLogout}>
            <LogOut size={15} /> Sign out
          </button>
        </div>
      </div>
    </>
  )
}
