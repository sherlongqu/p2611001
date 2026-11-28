import type { Task, TaskGroup } from '../types'

export function flowChain(groups: TaskGroup[]): TaskGroup[] {
  const stateGroups = groups.filter(g => g.config.role === 'state' || g.config.role === 'completed')
  const byId = new Map(stateGroups.map(g => [g.id, g]))
  const incoming = new Set(stateGroups.map(g => g.config.next_group_id).filter(Boolean) as string[])
  const head = stateGroups.find(g => !incoming.has(g.id) && g.config.role === 'state') ||
    stateGroups.find(g => g.config.is_default) ||
    stateGroups.find(g => g.config.role === 'state')
  if (!head) return []
  const chain: TaskGroup[] = []
  const seen = new Set<string>()
  let current: TaskGroup | undefined = head
  while (current && !seen.has(current.id)) {
    seen.add(current.id)
    chain.push(current)
    const next: string | undefined = current.config.next_group_id
    current = next ? byId.get(next) : undefined
  }
  return chain
}

export function previousState(groups: TaskGroup[], currentId?: string) {
  if (!currentId) return null
  return groups.find(g => g.config.next_group_id === currentId) || null
}

export function isTaskInList(task: Task) {
  return task.groups.some(g => g.config.role === 'list')
}

export function taskList(task: Task) {
  return task.groups.find(g => g.config.role === 'list')
}

export function totalSubtasks(task: Task) {
  return task.subtasks.length
}

export function doneSubtasks(task: Task) {
  return task.subtasks.filter(s => s.done).length
}
