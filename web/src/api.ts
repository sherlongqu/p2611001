import type {
  AuthSessionPayload,
  FlowConfig,
  FlowEditorDefinition,
  MenuConfig,
  MenuConfigView,
  GroupConfig,
  GroupTasksPayload,
  Suggestions,
  Task,
  TaskGroup,
  LogEntry,
} from './types'

const API_BASE = (import.meta.env.VITE_API_BASE as string | undefined) || '/api/v1'

let csrfToken = ''
let unauthorizedHandler: (() => void) | null = null

export function setCsrfToken(token: string) { csrfToken = token }
export function onUnauthorized(handler: () => void) {
  unauthorizedHandler = handler
  return () => { if (unauthorizedHandler === handler) unauthorizedHandler = null }
}

export class ApiError extends Error {
  code: string
  status: number
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !(options.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }
  const method = (options.method || 'GET').toUpperCase()
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method) && csrfToken) {
    headers.set('X-CSRF-Token', csrfToken)
  }
  const res = await fetch(`${API_BASE}${path}`, { ...options, headers, credentials: 'include' })
  const payload = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/login')) {
      csrfToken = ''
      unauthorizedHandler?.()
    }
    throw new ApiError(res.status, payload.error || 'REQUEST_FAILED', payload.message || 'Request failed')
  }
  return payload.data as T
}

export function attachmentURL(path: string) {
  if (path.startsWith('http')) return path
  return `${API_BASE.replace(/\/$/, '')}${path.replace(/^\/api\/v1/, '')}`
}

export const api = {
  login: async (username: string, password: string) => {
    const data = await request<AuthSessionPayload>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    })
    csrfToken = data.csrf_token
    return data
  },
  me: async () => {
    const data = await request<AuthSessionPayload>('/auth/me')
    csrfToken = data.csrf_token
    return data
  },
  logout: () => request<{ logged_out: boolean }>('/auth/logout', { method: 'POST' }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ changed: boolean }>('/auth/password', {
      method: 'POST',
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),
  listGroups: () => request<{ groups: TaskGroup[] }>('/groups'),
  createGroup: (body: { name: string; parent_id?: string | null; config: GroupConfig }) =>
    request<{ group: TaskGroup }>('/groups', { method: 'POST', body: JSON.stringify(body) }),
  updateGroup: (id: string, body: Record<string, unknown>) =>
    request<{ group: TaskGroup }>(`/groups/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteGroup: (id: string, cascade = false) =>
    request<{ deleted_group_ids: string[] }>(`/groups/${id}?cascade=${cascade}`, { method: 'DELETE' }),
  ensureGroup: (body: { name: string; parent_id?: string | null; config: GroupConfig }) =>
    request<{ group: TaskGroup }>('/groups/ensure', { method: 'POST', body: JSON.stringify(body) }),
  setFlow: (groupIds: string[]) =>
    request<{ groups: TaskGroup[] }>('/groups/flow', { method: 'PUT', body: JSON.stringify({ group_ids: groupIds }) }),
  getFlows: () => request<FlowConfig>('/flows'),
  saveFlows: (definition: FlowEditorDefinition) =>
    request<FlowConfig>('/flows', { method: 'PUT', body: JSON.stringify(definition) }),
  getContextMenu: () => request<MenuConfigView>('/context-menu'),
  saveContextMenu: (definition: MenuConfig) =>
    request<MenuConfigView>('/context-menu', { method: 'PUT', body: JSON.stringify(definition) }),
  moveTask: (id: string, fromGroupId: string, toGroupId: string) =>
    request<{ task: Task }>(`/tasks/${id}/move`, {
      method: 'POST',
      body: JSON.stringify({ from_group_id: fromGroupId, to_group_id: toGroupId }),
    }),
  dropTaskGroup: (id: string, sourceGroupId: string, targetGroupId: string) =>
    request<{ task: Task; operation: 'added' | 'moved' | 'flow_switched' | 'noop' }>(`/tasks/${id}/drop-group`, {
      method: 'POST',
      body: JSON.stringify({ source_group_id: sourceGroupId, target_group_id: targetGroupId }),
    }),
  suggestions: (id: string) => request<Suggestions>(`/groups/${id}/suggestions`),
  groupTasks: (id: string, includeChildren = false) =>
    request<GroupTasksPayload>(`/groups/${id}/tasks?include_children=${includeChildren}`),
  listTasks: (q = '') => request<{ tasks: Task[] }>(`/tasks${q ? `?q=${encodeURIComponent(q)}` : ''}`),
  createTask: (body: { title: string; group_id?: string | null; note?: string }) =>
    request<{ task: Task }>('/tasks', { method: 'POST', body: JSON.stringify(body) }),
  getTask: (id: string) => request<{ task: Task }>(`/tasks/${id}`),
  updateTask: (id: string, body: { title?: string; note?: string; subtasks?: Task['subtasks'] }) =>
    request<{ task: Task }>(`/tasks/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteTask: (id: string) => request<{ deleted: boolean }>(`/tasks/${id}`, { method: 'DELETE' }),
  advance: (id: string, nextGroupId?: string) =>
    request<{ task: Task }>(`/tasks/${id}/advance`, {
      method: 'POST',
      body: JSON.stringify({ next_group_id: nextGroupId || '' }),
    }),
  revert: (id: string, previousGroupId?: string) =>
    request<{ task: Task }>(`/tasks/${id}/revert`, {
      method: 'POST',
      body: JSON.stringify({ previous_group_id: previousGroupId || '' }),
    }),
  addGroup: (taskId: string, groupId: string) =>
    request<{ task: Task }>(`/tasks/${taskId}/groups/${groupId}`, { method: 'POST' }),
  removeGroup: (taskId: string, groupId: string) =>
    request<{ task: Task }>(`/tasks/${taskId}/groups/${groupId}`, { method: 'DELETE' }),
  sortTask: (taskId: string, groupId: string, sortOrder: string) =>
    request<{ task: Task }>(`/tasks/${taskId}/groups/${groupId}/sort`, {
      method: 'PATCH',
      body: JSON.stringify({ sort_order: sortOrder }),
    }),
  upload: async (taskId: string, file: File) => {
    const form = new FormData()
    form.append('file', file)
    return request<{ task: Task }>(`/tasks/${taskId}/attachments`, { method: 'POST', body: form })
  },
  deleteAttachment: (id: string) =>
    request<{ deleted: boolean }>(`/attachments/${id}`, { method: 'DELETE' }),
  logs: (id: string) => request<{ logs: LogEntry[] }>(`/tasks/${id}/logs`),
  getAttachmentBlob: async (id: string) => {
    const res = await fetch(`${API_BASE}/attachments/${id}`, { credentials: 'include' })
    if (!res.ok) {
      if (res.status === 401) {
        csrfToken = ''
        unauthorizedHandler?.()
      }
      const payload = await res.json().catch(() => ({}))
      throw new ApiError(res.status, payload.error || 'ATTACHMENT_FAILED', payload.message || 'Failed to load attachment')
    }
    return res.blob()
  },
  downloadAttachment: async (id: string, fileName: string) => {
    const blob = await api.getAttachmentBlob(id)
    const objectURL = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = objectURL
    anchor.download = fileName
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    window.setTimeout(() => URL.revokeObjectURL(objectURL), 2000)
  },
}
