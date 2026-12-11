import { afterEach, describe, expect, it, vi } from 'vitest'
import { KeyboardInput } from '../input'
import { Dir } from '@/net/codec'

/** A KeyboardInput whose onChange only records the directions it reports. */
function newInput() {
  const onChange = vi.fn<(dir: Dir) => void>()
  return { input: new KeyboardInput(onChange), onChange }
}

/** The directions reported so far, oldest first. */
function reported(onChange: ReturnType<typeof newInput>['onChange']): Dir[] {
  return onChange.mock.calls.map(([dir]) => dir)
}

describe('KeyboardInput', () => {
  it.each([
    ['ArrowUp', Dir.Up],
    ['ArrowDown', Dir.Down],
    ['ArrowLeft', Dir.Left],
    ['ArrowRight', Dir.Right],
    ['KeyW', Dir.Up],
    ['KeyS', Dir.Down],
    ['KeyA', Dir.Left],
    ['KeyD', Dir.Right],
  ])('%s moves %i', (code, dir) => {
    const { input, onChange } = newInput()

    expect(input.keyDown(code)).toBe(true) // true: a game key, the page must not scroll

    expect(reported(onChange)).toEqual([dir])
  })

  it('stops when the key is released', () => {
    const { input, onChange } = newInput()

    input.keyDown('ArrowRight')
    input.keyUp('ArrowRight')

    expect(reported(onChange)).toEqual([Dir.Right, Dir.None])
  })

  it('the most recently pressed key wins', () => {
    const { input, onChange } = newInput()

    input.keyDown('ArrowRight')
    input.keyDown('ArrowUp')

    expect(reported(onChange)).toEqual([Dir.Right, Dir.Up])
  })

  it('releasing the newest key falls back to one still held', () => {
    const { input, onChange } = newInput()

    input.keyDown('ArrowRight')
    input.keyDown('ArrowUp')
    input.keyUp('ArrowUp')

    expect(reported(onChange)).toEqual([Dir.Right, Dir.Up, Dir.Right])
  })

  it('releasing an older key changes nothing', () => {
    const { input, onChange } = newInput()

    input.keyDown('ArrowRight')
    input.keyDown('ArrowUp')
    input.keyUp('ArrowRight')

    expect(reported(onChange)).toEqual([Dir.Right, Dir.Up])
  })

  it('a key that is already held changes nothing (auto-repeat)', () => {
    const { input, onChange } = newInput()

    input.keyDown('ArrowRight')
    input.keyDown('ArrowUp')
    input.keyDown('ArrowRight') // the OS repeats the older key: it must not jump back on top

    expect(reported(onChange)).toEqual([Dir.Right, Dir.Up])
  })

  it('reports only changes of direction', () => {
    // Two keys for the same direction: pressing the second or releasing one of
    // them leaves the direction as it is, so nothing is sent.
    const { input, onChange } = newInput()

    input.keyDown('ArrowUp')
    input.keyDown('KeyW')
    input.keyUp('ArrowUp')

    expect(reported(onChange)).toEqual([Dir.Up])
  })

  it('ignores other keys', () => {
    const { input, onChange } = newInput()

    expect(input.keyDown('KeyX')).toBe(false) // false: not ours, the browser may handle it
    input.keyUp('KeyX')

    expect(onChange).not.toHaveBeenCalled()
  })

  it('releaseAll stops the player', () => {
    const { input, onChange } = newInput()
    input.keyDown('ArrowRight')
    input.keyDown('ArrowUp')

    input.releaseAll()
    input.keyUp('ArrowUp') // the keyup that arrives later changes nothing

    expect(reported(onChange)).toEqual([Dir.Right, Dir.Up, Dir.None])
  })

  it('releaseAll with no key held reports nothing', () => {
    const { input, onChange } = newInput()

    input.releaseAll()

    expect(onChange).not.toHaveBeenCalled()
  })
})

describe('KeyboardInput.attach', () => {
  let detach: (() => void) | null = null

  afterEach(() => {
    detach?.() // never leave listeners on the shared test window
    detach = null
  })

  /** Sends a key event to the window and returns it, so the test can check it. */
  function press(type: 'keydown' | 'keyup', code: string): KeyboardEvent {
    const event = new KeyboardEvent(type, { code, cancelable: true })
    window.dispatchEvent(event)
    return event
  }

  it('listens to keydown and keyup on the window', () => {
    const { input, onChange } = newInput()
    detach = input.attach(window)

    press('keydown', 'ArrowLeft')
    press('keyup', 'ArrowLeft')

    expect(reported(onChange)).toEqual([Dir.Left, Dir.None])
  })

  it('stops the page from scrolling on game keys only', () => {
    const { input } = newInput()
    detach = input.attach(window)

    expect(press('keydown', 'ArrowDown').defaultPrevented).toBe(true)
    expect(press('keydown', 'KeyX').defaultPrevented).toBe(false)
  })

  it('releases every key when the window loses focus', () => {
    const { input, onChange } = newInput()
    detach = input.attach(window)
    press('keydown', 'ArrowRight')

    window.dispatchEvent(new Event('blur'))

    expect(reported(onChange)).toEqual([Dir.Right, Dir.None])
  })

  it('releases every key when the page is hidden', () => {
    const { input, onChange } = newInput()
    detach = input.attach(window)
    press('keydown', 'ArrowRight')

    document.dispatchEvent(new Event('visibilitychange'))

    expect(reported(onChange)).toEqual([Dir.Right, Dir.None])
  })

  it('detach removes every listener', () => {
    const { input, onChange } = newInput()
    input.attach(window)() // attach, then detach at once

    press('keydown', 'ArrowRight')
    window.dispatchEvent(new Event('blur'))

    expect(onChange).not.toHaveBeenCalled()
  })
})
