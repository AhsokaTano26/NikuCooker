import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, expect, it, vi } from 'vitest'
import ReviewQueueView from './ReviewQueueView.vue'

const mocks = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('@/api/client', () => ({
  API_BASE: '/api/v1', ApiError: class extends Error {},
  api: { qc: { list: mocks.list }, segments: { list: vi.fn().mockResolvedValue({ items: [] }) } },
}))
beforeEach(() => {
  setActivePinia(createPinia())
  mocks.list.mockReset().mockResolvedValue({ items: [], summary: { error: 1, warning: 1, info: 0 } })
})
it('requests findings for the selected severity', async () => {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:id/review', component: ReviewQueueView }, { path: '/projects/:id/editor', component: { template: '<div />' } }] })
  await router.push('/projects/project-1/review')
  const wrapper = mount(ReviewQueueView, { global: { plugins: [router] } })
  await flushPromises()
  await wrapper.findAll('button').find((button) => button.text() === '错误')!.trigger('click')
  await flushPromises()
  expect(mocks.list).toHaveBeenLastCalledWith('project-1', { limit: 300, severity: 'error' })
  wrapper.unmount()
})
