import {
  BookOpen,
  Briefcase,
  CalendarDays,
  CheckCircle2,
  Folder,
  FolderOpen,
  Home,
  Inbox,
  Layers3,
  List,
  Repeat2,
  Star,
  Sun,
  Tag,
  Bell,
} from 'lucide-react'
import type { TaskGroup } from '../types'

export function roleIcon(role?: string) {
  switch (role) {
    case 'myday': return Sun
    case 'important': return Star
    case 'planned': return CalendarDays
    case 'completed': return CheckCircle2
    case 'folder': return Folder
    case 'repeat': return Repeat2
    case 'notify': return Bell
    case 'date': return CalendarDays
    case 'list': return List
    default: return Inbox
  }
}

export function customIcon(name?: string) {
  switch (name) {
    case 'briefcase': return Briefcase
    case 'home': return Home
    case 'book': return BookOpen
    case 'tag': return Tag
    case 'layers': return Layers3
    case 'folder': return Folder
    default: return undefined
  }
}

export function GroupIcon({
  group,
  size = 17,
  open = false,
  className,
}: {
  group: Pick<TaskGroup, 'config'>
  size?: number
  open?: boolean
  className?: string
}) {
  const Custom = customIcon(group.config.icon)
  const Icon = Custom || (open ? FolderOpen : roleIcon(group.config.role))
  return <Icon size={size} strokeWidth={1.8} className={className} />
}
