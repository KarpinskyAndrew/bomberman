import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'

import ArenaView from '../ArenaView.vue'
import type { ArenaStatus } from '@/game/arenaSession'

/** What the fake ArenaSession remembers, so a test can play the session. */
interface FakeSession {
  canvas: HTMLCanvasElement
  onStatus: (status: ArenaStatus) => void
  close: Mock<() => void>
}

// vi.mock runs before the imports above, so the list it fills must be created
// with vi.hoisted, which runs even earlier.
const sessions = vi.hoisted((): FakeSession[] => [])

// The page gets this class instead of the real ArenaSession: no socket, no drawing.
vi.mock('@/game/arenaSession', () => ({
  ArenaSession: class {
    canvas: HTMLCanvasElement
    onStatus: (status: ArenaStatus) => void
    close = vi.fn<() => void>()

    constructor(canvas: HTMLCanvasElement, onStatus: (status: ArenaStatus) => void) {
      this.canvas = canvas
      this.onStatus = onStatus
      sessions.push(this)
    }
  },
}))

/** The one session the page started; fails if it started none or several. */
function onlySession(): FakeSession {
  expect(sessions).toHaveLength(1)
  const session = sessions[0]
  if (session === undefined) {
    throw new Error('the page started no session')
  }
  return session
}

/** The session reports a new status; nextTick lets Vue update the page. */
async function report(status: ArenaStatus): Promise<void> {
  onlySession().onStatus(status)
  await nextTick()
}

beforeEach(() => {
  sessions.length = 0 // empty the list without replacing it: the mock holds this array
})

describe('ArenaView', () => {
  it('starts a session on its own canvas when it mounts', () => {
    const wrapper = mount(ArenaView)

    expect(onlySession().canvas).toBe(wrapper.get('canvas').element)
  })

  it('shows a loading text and hides the canvas until the game starts', () => {
    const wrapper = mount(ArenaView)

    expect(wrapper.text()).toContain('Loading the arena')
    expect(wrapper.get('canvas').isVisible()).toBe(false)
  })

  it('shows the arena when the game starts', async () => {
    const wrapper = mount(ArenaView)

    await report('playing')

    expect(wrapper.text()).not.toContain('Loading the arena')
    expect(wrapper.get('canvas').isVisible()).toBe(true)
  })

  it.each([
    ['full', 'The arena is full'],
    ['lost', 'Lost the connection'],
  ] as const)('tells the player why the game ended: %s', async (status, text) => {
    const wrapper = mount(ArenaView)
    await report('playing')

    await report(status)

    expect(wrapper.get('[role="alert"]').text()).toContain(text)
    expect(wrapper.get('canvas').isVisible()).toBe(false)
  })

  it('closes the session when the page goes away', () => {
    const wrapper = mount(ArenaView)

    wrapper.unmount()

    expect(onlySession().close).toHaveBeenCalledOnce()
  })
})
