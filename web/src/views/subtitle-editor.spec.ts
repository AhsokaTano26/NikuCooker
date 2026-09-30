import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import SubtitleEditorView from './SubtitleEditorView.vue'
import type { Segment } from '@/types/api'

const mocks = vi.hoisted(() => ({
  list: vi.fn(),
  update: vi.fn(),
  review: vi.fn(),
  split: vi.fn(),
  merge: vi.fn(),
}))

let records: Segment[] = []

vi.mock('@/api/client', () => ({
  API_BASE: '/api/v1',
  ApiError: class ApiError extends Error {},
  api: {
    projects: {
      get: vi.fn().mockResolvedValue({
        id: 'project-1',
        name: '第一话',
        duration: 120,
        segment_count: 2,
        needs_review_count: 2,
      }),
      editorMedia: vi.fn().mockResolvedValue({
        status: 'ready',
        source_url: '/source.mp4',
        direct_playback: true,
        media_kind: 'video',
      }),
      prepareEditorMedia: vi.fn(),
    },
    segments: {
      list: mocks.list,
      get: vi.fn(),
      update: mocks.update,
      review: mocks.review,
      translate: vi.fn(),
      split: mocks.split,
      merge: mocks.merge,
      bulk: vi.fn(),
    },
  },
}))

function segment(ordinal: number): Segment {
  return {
    id: `segment-${ordinal}`,
    ordinal,
    start: (ordinal - 1) * 3,
    end: ordinal * 3,
    speaker: null,
    source_language: 'ja',
    target_language: 'zh-Hans',
    source_text: `原文 ${ordinal}`,
    translated_text: `译文 ${ordinal}`,
    words: [],
    asr_confidence: null,
    translation_confidence: null,
    cps: 4,
    needs_review: true,
    review_state: 'pending',
    is_edited: false,
    tags: [],
    metadata: {},
    qc: [
      {
        id: `qc-${ordinal}`,
        segment_id: `segment-${ordinal}`,
        segment_ordinal: ordinal,
        stage: 'qc',
        severity: 'warning',
        code: 'fast',
        message: '阅读速度过快',
        suggestion: '缩短译文',
        resolved: false,
        created_at: '2026-09-23T00:00:00Z',
      },
    ],
  }
}

function pendingPage() {
  let resolve!: (value: { items: Segment[]; total: number; limit: number; offset: number }) => void
  let reject!: (error: Error) => void
  const promise = new Promise<{ items: Segment[]; total: number; limit: number; offset: number }>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

async function renderEditor() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:id', component: { template: '<div />' } },
      { path: '/projects/:id/editor', component: { template: '<div />' } },
    ],
  })
  await router.push('/projects/project-1/editor?filter=review')
  await router.isReady()

  const wrapper = mount(SubtitleEditorView, {
    global: { plugins: [router] },
  })
  await flushPromises()
  return wrapper
}

describe('subtitle review workflow', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    records = [segment(1), segment(2)]
    mocks.list.mockReset().mockImplementation(async (_projectId: string, query: { needs_review?: boolean; offset?: number; limit?: number; order?: string; at_time?: number; desc?: boolean }) => {
      const items = query.needs_review ? records.filter((line) => line.needs_review) : records
      const matching = query.at_time === undefined ? items : items.filter((line) => line.start <= query.at_time! && line.end > query.at_time!)
      const sorted = query.order === 'start' ? [...matching].sort((a, b) => a.start - b.start) : matching
      if (query.desc) sorted.reverse()
      const offset = query.offset ?? 0
      return { items: sorted.slice(offset, offset + (query.limit ?? 200)), total: items.length, limit: 200, offset }
    })
    mocks.update.mockReset().mockImplementation(async (_projectId: string, id: string, body: Record<string, unknown>) => {
      const index = records.findIndex((line) => line.id === id)
      records[index] = { ...records[index]!, ...body, is_edited: true }
      return records[index]
    })
    mocks.split.mockReset()
    mocks.merge.mockReset()
    mocks.review.mockReset().mockImplementation(async (_projectId: string, id: string, state: Segment['review_state']) => {
      const index = records.findIndex((line) => line.id === id)
      records[index] = { ...records[index]!, review_state: state, needs_review: state === 'pending' }
      return records[index]
    })
  })

  it('keeps unsaved text when clicking the selected line again', async () => {
    const wrapper = await renderEditor()
    await wrapper.get('textarea').setValue('尚未保存')
    await wrapper.get('[aria-label="审校第 1 条字幕"]').trigger('click')
    expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('尚未保存')
    wrapper.unmount()
  })

  it.each(['split', 'merge'] as const)('refreshes the selected draft after %s', async (action) => {
    mocks[action].mockImplementation(async () => {
      records[0] = { ...records[0]!, end: action === 'split' ? 1.5 : 6, translated_text: action === 'split' ? null : '合并译文', source_text: '新原文' }
      return action === 'split' ? { first: records[0], second: records[1] } : { merged: records[0], absorbed: records[1] }
    })
    const wrapper = await renderEditor()
    await wrapper.findAll('button').find((button) => button.text() === (action === 'split' ? '从中间拆分' : '合并下一条'))!.trigger('click')
    await flushPromises()
    expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe(action === 'split' ? '' : '合并译文')
    await wrapper.get('textarea').setValue('后续修改')
    await wrapper.findAll('button').find((button) => button.text() === '仅保存修改')!.trigger('click')
    await flushPromises()
    expect(mocks.update).toHaveBeenCalledWith('project-1', 'segment-1', expect.objectContaining({ end: action === 'split' ? 1.5 : 6 }))
    wrapper.unmount()
  })

  it.each([{ filtered: false, target: 400 }, { filtered: true, target: 598 }, { filtered: false, target: 600 }])('loads skipped playback page $target with filtered rows: $filtered', async ({ filtered, target }) => {
    records = Array.from({ length: 600 }, (_, index) => ({ ...segment(index + 1), needs_review: !filtered || index % 2 === 1 }))
    const wrapper = await renderEditor()
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = records[target - 1]!.start + 0.5
    await player.trigger('timeupdate')
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain(`第 ${target} 条`)
    expect(mocks.list).toHaveBeenCalledWith('project-1', expect.objectContaining({ offset: filtered ? 200 : Math.floor((target - 1) / 200) * 200 }))
    expect(mocks.list.mock.calls.every((call) => call[1].at_time === undefined ? call[1].limit === 200 : call[1].limit === 1 && call[1].desc === true)).toBe(true)
    expect(mocks.list.mock.calls.length).toBeLessThanOrEqual(7)
    wrapper.unmount()
  })

  it('locates a long overlapping subtitle beyond the end of a start-sorted page', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    records[200] = { ...records[200]!, end: 2500 }
    const wrapper = await renderEditor()
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = 2000
    await player.trigger('timeupdate')
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 201 条')
    expect(mocks.list).toHaveBeenCalledWith('project-1', expect.objectContaining({ at_time: 2000, limit: 1, order: 'start', desc: true }))
    wrapper.unmount()
  })

  it('checks a seek even when a loaded older long line contains the time', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    records[0] = { ...records[0]!, end: 5000 }
    const wrapper = await renderEditor()
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = 1197.5
    await player.trigger('seeked')
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 400 条')
    wrapper.unmount()
  })

  it('queries beyond the loaded window during continuous playback without repeating within an established interval', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    records[0] = { ...records[0]!, end: 5000 }
    const wrapper = await renderEditor()
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = 610
    await player.trigger('timeupdate')
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 204 条')
    ;(player.element as HTMLVideoElement).currentTime = 2200
    await player.trigger('seeked')
    await flushPromises()
    const queries = mocks.list.mock.calls.filter((call) => call[1].at_time !== undefined).length
    for (const time of [2201, 2202, 2203]) {
      ;(player.element as HTMLVideoElement).currentTime = time
      await player.trigger('timeupdate')
      await flushPromises()
    }
    expect(mocks.list.mock.calls.filter((call) => call[1].at_time !== undefined)).toHaveLength(queries)
    wrapper.unmount()
  })

  it('ignores errors from a page request belonging to an older filter generation', async () => {
    const oldPage = pendingPage()
    const newPage = pendingPage()
    mocks.list.mockReturnValueOnce(oldPage.promise)
    const wrapper = await renderEditor()
    mocks.list.mockReturnValueOnce(newPage.promise)
    await wrapper.get('input[placeholder="搜索原文或译文"]').setValue('原文')
    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()
    oldPage.reject(new Error('旧筛选请求失败'))
    await flushPromises()
    expect(wrapper.text()).not.toContain('旧筛选请求失败')
    expect((wrapper.vm as unknown as { listLoading: boolean }).listLoading).toBe(true)
    newPage.resolve({ items: records, total: records.length, limit: 200, offset: 0 })
    await flushPromises()
    expect(wrapper.find('[aria-label="审校第 1 条字幕"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps loading until every pending page in the current generation finishes', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    const wrapper = await renderEditor()
    const first = pendingPage()
    const second = pendingPage()
    const implementation = mocks.list.getMockImplementation()!
    mocks.list.mockImplementation((id, query) => query.offset === 200 ? first.promise : query.offset === 400 ? second.promise : implementation(id, query))
    const scroller = wrapper.get('div.overflow-auto')
    ;(scroller.element as HTMLElement).scrollTop = 199 * 92
    await scroller.trigger('scroll')
    ;(scroller.element as HTMLElement).scrollTop = 400 * 92
    await scroller.trigger('scroll')
    first.resolve({ items: records.slice(200, 400), total: 600, offset: 200, limit: 200 })
    await flushPromises()
    expect((wrapper.vm as unknown as { listLoading: boolean }).listLoading).toBe(true)
    second.resolve({ items: records.slice(400), total: 600, offset: 400, limit: 200 })
    await flushPromises()
    expect((wrapper.vm as unknown as { listLoading: boolean }).listLoading).toBe(false)
    wrapper.unmount()
  })

  it('starts a new generation lookup without waiting for an obsolete seek', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    const wrapper = await renderEditor()
    const oldLookup = pendingPage()
    mocks.list.mockReturnValueOnce(oldLookup.promise)
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = 1197.5
    await player.trigger('seeked')
    await wrapper.get('input[placeholder="搜索原文或译文"]').setValue('原文')
    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()
    ;(player.element as HTMLVideoElement).currentTime = 1797.5
    await player.trigger('seeked')
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 600 条')
    oldLookup.resolve({ items: [records[399]!], total: 1, limit: 1, offset: 0 })
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 600 条')
    wrapper.unmount()
  })

  it('does not let an obsolete finally release the new generation lookup', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    const wrapper = await renderEditor()
    const older = pendingPage()
    const newer = pendingPage()
    mocks.list.mockReturnValueOnce(older.promise)
    const player = wrapper.get('video')
    ;(player.element as HTMLVideoElement).currentTime = 1197.5
    await player.trigger('seeked')
    await wrapper.get('input[placeholder="搜索原文或译文"]').setValue('原文')
    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()
    mocks.list.mockReturnValueOnce(newer.promise)
    ;(player.element as HTMLVideoElement).currentTime = 1797.5
    await player.trigger('seeked')
    older.resolve({ items: [records[399]!], total: 1, limit: 1, offset: 0 })
    await flushPromises()
    ;(player.element as HTMLVideoElement).currentTime = 1797.8
    await player.trigger('seeked')
    expect(mocks.list.mock.calls.filter((call) => call[1].at_time !== undefined)).toHaveLength(2)
    newer.resolve({ items: [records[599]!], total: 1, limit: 1, offset: 0 })
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 600 条')
    wrapper.unmount()
  })

  it('waits for the existing page request when a paused seek targets a page already loading', async () => {
    records = Array.from({ length: 600 }, (_, index) => segment(index + 1))
    const wrapper = await renderEditor()
    const page = pendingPage()
    const implementation = mocks.list.getMockImplementation()!
    mocks.list.mockImplementation((id, query) => query.order === 'ordinal' && query.offset === 400 ? page.promise : implementation(id, query))
    const scroller = wrapper.get('div.overflow-auto')
    ;(scroller.element as HTMLElement).scrollTop = 400 * 92
    await scroller.trigger('scroll')
    await flushPromises()
    const player = wrapper.get('video')
    expect((player.element as HTMLVideoElement).paused).toBe(true)
    ;(player.element as HTMLVideoElement).currentTime = 1797.5
    await player.trigger('seeked')
    await flushPromises()
    page.resolve({ items: records.slice(400), total: 600, offset: 400, limit: 200 })
    await flushPromises()
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 600 条')
    expect(mocks.list.mock.calls.filter((call) => call[1].order === 'ordinal' && call[1].offset === 400)).toHaveLength(1)
    wrapper.unmount()
  })

  it('saves an edited line, approves it and advances to the next review item', async () => {
    const wrapper = await renderEditor()

    expect(wrapper.text()).toContain('选择问题段')
    await wrapper.get('textarea').setValue('修正后的译文')
    await wrapper.get('[data-test="save-and-approve"]').trigger('click')
    await flushPromises()

    expect(mocks.update).toHaveBeenCalledWith('project-1', 'segment-1', expect.objectContaining({
      translated_text: '修正后的译文',
    }))
    expect(mocks.review).toHaveBeenCalledWith('project-1', 'segment-1', 'approved')
    expect(wrapper.get('[data-test="selected-segment"]').text()).toContain('第 2 条')
  })

  it('approves an unchanged line without pretending it was edited', async () => {
    const wrapper = await renderEditor()

    await wrapper.get('[data-test="approve-segment"]').trigger('click')
    await flushPromises()

    expect(mocks.update).not.toHaveBeenCalled()
    expect(mocks.review).toHaveBeenCalledWith('project-1', 'segment-1', 'approved')
    expect(wrapper.text()).not.toContain('打回')
    expect(wrapper.text()).toContain('保留待审')
  })

  it('leads back to final generation when the review queue is empty', async () => {
    records = [segment(1)]
    const wrapper = await renderEditor()

    await wrapper.get('[data-test="approve-segment"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('待审校字幕已经全部处理完')
    expect(wrapper.get('[data-test="finish-review"]').attributes('href')).toBe('/projects/project-1')
  })
})
