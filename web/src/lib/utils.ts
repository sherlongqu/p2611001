export function cn(...parts: Array<string | false | null | undefined>) {
  return parts.filter(Boolean).join(' ')
}

export function groupBy<T, K extends string | number>(items: T[], key: (item: T) => K) {
  const map = new Map<K, T[]>()
  for (const item of items) {
    const k = key(item)
    const arr = map.get(k) || []
    arr.push(item)
    map.set(k, arr)
  }
  return map
}

export function countDescendants(
  groups: { id: string; parent_id: string | null; task_count: number }[],
  rootId: string,
): number {
  const children = new Map<string, typeof groups>()
  for (const g of groups) {
    if (g.parent_id) {
      const arr = children.get(g.parent_id) || []
      arr.push(g)
      children.set(g.parent_id, arr)
    }
  }
  let total = 0
  const walk = (id: string) => {
    const g = groups.find(x => x.id === id)
    if (g) total += g.task_count
    for (const c of children.get(id) || []) walk(c.id)
  }
  walk(rootId)
  return total
}
