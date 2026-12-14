import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import App from '../App.vue'
import router from '../router'

// The arena page starts a session; no game server runs in tests.
vi.mock('@/game/arenaSession', () => ({
  ArenaSession: class {
    close(): void {}
  },
}))

afterEach(() => {
  vi.restoreAllMocks()
})

describe('App', () => {
  it('shows the landing page at /', async () => {
    await router.push('/')
    const wrapper = mount(App, {
      global: { plugins: [router] },
    })
    expect(wrapper.get('h1').text()).toBe('BomberMan Online')
  })

  it('shows the arena page at /arena/local', async () => {
    await router.push('/arena/local')
    const wrapper = mount(App, { global: { plugins: [router] } })

    expect(wrapper.get('h1').text()).toBe('Arena')
  })
})
