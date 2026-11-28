export type Role =
  | 'myday'
  | 'important'
  | 'planned'
  | 'folder'
  | 'list'
  | 'state'
  | 'completed'
  | 'date'
  | 'notify'
  | 'repeat'
  | string

export interface AuthUser {
  id: string
  username: string
  last_login_at?: string | null
}

export interface AuthSessionPayload {
  user: AuthUser
  csrf_token: string
  expires_at: string
}

export interface GroupConfig {
  is_default?: boolean
  next_group_id?: string
  reset_cron?: string
  deadline_at?: string
  notify_at?: string
  notify_cron?: string
  spawn_cron?: string
  spawn_target_group_ids?: string[]
  role?: Role
  color?: string
  icon?: string
  hidden?: boolean
  import_key?: string
}

export interface TaskGroup {
  id: string
  parent_id: string | null
  name: string
  sort_order: string
  config: GroupConfig
  created_at: string
  task_count: number
  total_count: number
  depth: number
}

export interface Subtask {
  title: string
  done: boolean
}

export interface GroupRef {
  id: string
  name: string
  parent_id?: string | null
  sort_order: string
  config: GroupConfig
}

export interface FlowOption {
  id: string
  name: string
  role: string
}

export interface TaskState {
  group_id: string
  name: string
  role: string
  flow_id: string
  flow_name: string
  next_groups: FlowOption[]
  previous_groups: FlowOption[]
}

export interface FlowEditorNode {
  next: string[]
}

export interface FlowEditorFlow {
  id?: string
  name: string
  nodes: Record<string, FlowEditorNode>
}

export interface FlowEditorDefinition {
  version: number
  flows: FlowEditorFlow[]
}

export interface FlowGroupOption {
  id: string
  name: string
  role: string
}

export interface FlowConfig {
  definition: FlowEditorDefinition
  groups: FlowGroupOption[]
}

export interface MenuMembershipAction {
  id: string
  target: string
  mode: 'toggle' | 'add' | 'remove'
  label?: string
  order: number
  enabled: boolean
}

export interface MenuMoveRule {
  id: string
  source: string
  targets: string[]
  show: boolean
  order: number
}

export interface MenuConfig {
  version: number
  show_move: boolean
  show_flow: boolean
  membership_actions: MenuMembershipAction[]
  move_rules: MenuMoveRule[]
}

export interface MenuConfigView {
  definition: MenuConfig
  groups: FlowGroupOption[]
}

export interface Attachment {
  id: string
  file_name: string
  mime_type: string
  file_size: number
  uploaded_at: string
  url: string
}

export interface LogEntry {
  id: string
  event_type: string
  payload: Record<string, any>
  occurred_at: string
}

export interface Task {
  id: string
  title: string
  subtasks: Subtask[]
  note: string
  created_at: string
  updated_at: string
  groups: GroupRef[]
  state?: TaskState
  completed: boolean
  completed_at?: string
  due_at?: string
  due_group_id?: string
  due_group_name?: string
  reminder_at?: string
  reminder_cron?: string
  notify_group_id?: string
  repeat_cron?: string
  repeat_group_id?: string
  important: boolean
  my_day: boolean
  attachment_count: number
  attachments: Attachment[]
  sort_order?: string
  logs?: LogEntry[]
}

export interface Suggestions {
  my_day_group: string
  yesterday: Task[]
  due: Task[]
  generated_at: string
}


export interface GroupTasksPayload {
  group: TaskGroup
  tasks: Task[]
}
