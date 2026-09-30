import type { PipelineView, Segment } from '@/types/api'

/** Finds the segment containing a playback time in a start-sorted window. */
export function findActiveSegmentIndex(lines: Segment[], time: number): number {
  let low = 0
  let high = lines.length - 1

  // Find the last line whose start has been reached. End times need not be
  // monotonic: an earlier long subtitle may outlive several later short ones.
  while (low <= high) {
    const middle = Math.floor((low + high) / 2)
    const line = lines[middle]
    if (line === undefined) return -1
    if (line.start <= time) low = middle + 1
    else high = middle - 1
  }
  for (let index = high; index >= 0; index--) {
    const line = lines[index]
    if (line && time < line.end) return index
  }
  return -1
}

/** Honest overall progress when stages have equal weight. */
export function pipelineProgress(view: PipelineView | null | undefined): {
  fraction: number
  completed: number
  current: number
  total: number
} {
  const stages = view?.stages ?? []
  if (stages.length === 0) return { fraction: 0, completed: 0, current: 0, total: 0 }

  // Older runs can leave a disabled optional stage recorded as `pending` even
  // though the job itself has reached its authoritative terminal state. Once
  // the job says it completed, showing 91% forever is less truthful than
  // treating every stage as settled.
  if (view?.job?.status === 'completed') {
    return {
      fraction: 1,
      completed: stages.length,
      current: stages.length,
      total: stages.length,
    }
  }

  const completed = stages.filter((stage) =>
    ['completed', 'cached', 'skipped'].includes(stage.status),
  ).length
  const runningIndex = stages.findIndex((stage) => stage.status === 'running')
  const runningProgress = runningIndex >= 0 ? Math.max(0, Math.min(1, stages[runningIndex]?.progress ?? 0)) : 0

  return {
    fraction: (completed + runningProgress) / stages.length,
    completed,
    current: runningIndex >= 0 ? runningIndex + 1 : Math.min(completed, stages.length),
    total: stages.length,
  }
}
