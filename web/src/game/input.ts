import { Dir } from '@/net/codec'

/** Which physical key (event.code) moves which way: arrows and WASD (SPEC §4.3). */
const KEY_DIRS: Readonly<Record<string, Dir>> = {
  ArrowUp: Dir.Up,
  ArrowDown: Dir.Down,
  ArrowLeft: Dir.Left,
  ArrowRight: Dir.Right,
  KeyW: Dir.Up,
  KeyS: Dir.Down,
  KeyA: Dir.Left,
  KeyD: Dir.Right,
}

/**
 * Turns arrow keys and WASD into the held direction (SPEC §4.3, GUI-PLAN §7):
 * the most recently pressed key that is still held wins. onChange is called
 * only when that direction changes.
 */
export class KeyboardInput {
  private readonly onChange: (dir: Dir) => void
  /** The held game keys, oldest first: the last one decides the direction. */
  private held: string[] = []
  private dir: Dir = Dir.None

  constructor(onChange: (dir: Dir) => void) {
    this.onChange = onChange
  }

  /** A key went down. Returns true if it is a game key (the caller then stops the page scrolling). */
  keyDown(code: string): boolean {
    if (!(code in KEY_DIRS)) {
      return false
    }
    if (!this.held.includes(code)) {
      this.held.push(code) // an auto-repeat of a held key must not move it back on top
      this.update()
    }
    return true
  }

  /** A key went up. */
  keyUp(code: string): void {
    const i = this.held.indexOf(code)
    if (i === -1) {
      return // not a game key, or already forgotten by releaseAll
    }
    this.held.splice(i, 1)
    this.update()
  }

  /** Forgets every held key, for example when the window loses focus. */
  releaseAll(): void {
    this.held = []
    this.update()
  }

  /** Listens to the keyboard on target until the returned function is called. */
  attach(target: Window): () => void {
    const onKeyDown = (event: KeyboardEvent) => {
      if (this.keyDown(event.code)) {
        event.preventDefault() // arrow keys would scroll the page
      }
    }
    const onKeyUp = (event: KeyboardEvent) => {
      this.keyUp(event.code)
    }
    // The keyup of a key held while the window loses focus goes to another
    // app: without this the player would keep walking.
    const onLost = () => {
      this.releaseAll()
    }

    target.addEventListener('keydown', onKeyDown)
    target.addEventListener('keyup', onKeyUp)
    target.addEventListener('blur', onLost)
    target.document.addEventListener('visibilitychange', onLost)

    return () => {
      target.removeEventListener('keydown', onKeyDown)
      target.removeEventListener('keyup', onKeyUp)
      target.removeEventListener('blur', onLost)
      target.document.removeEventListener('visibilitychange', onLost)
    }
  }

  /** Recomputes the direction from the newest held key and reports a change. */
  private update(): void {
    const newest = this.held[this.held.length - 1] // undefined when nothing is held
    const dir = newest === undefined ? Dir.None : (KEY_DIRS[newest] ?? Dir.None)
    if (dir !== this.dir) {
      this.dir = dir
      this.onChange(dir)
    }
  }
}
