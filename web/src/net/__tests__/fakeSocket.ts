/**
 * A stand-in for the browser WebSocket. It never connects anywhere: the test
 * plays the server by calling receive(), receiveBinary() and drop().
 */
export class FakeSocket {
  /** The socket the code under test created last, so the test can reach it. */
  static last: FakeSocket | null = null

  readonly url: string
  binaryType = 'blob' // the browser's default
  onmessage: ((event: { data: string | ArrayBuffer }) => void) | null = null
  onclose: ((event: { code: number }) => void) | null = null
  closed = false
  /** Every frame the code sent, in order */
  readonly sent: Uint8Array[] = []

  constructor(url: string) {
    this.url = url
    FakeSocket.last = this
  }

  send(data: Uint8Array): void {
    this.sent.push(data)
  }
  close(): void {
    this.closed = true
  }

  /** The server sends a text message. */
  receive(data: string): void {
    this.onmessage?.({ data })
  }

  /** The server sends a binary message: the browser delivers it as an ArrayBuffer. */
  receiveBinary(bytes: Uint8Array): void {
    this.onmessage?.({ data: bytes.slice().buffer })
  }

  /** The connection ends with code: the browser fires close after an error, too. */
  drop(code = 1006): void {
    this.onclose?.({ code })
  }
}

/** Returns the socket the code created last, failing loudly if there is none. */
export function lastSocket(): FakeSocket {
  if (FakeSocket.last === null) {
    throw new Error('no WebSocket was created')
  }
  return FakeSocket.last
}
