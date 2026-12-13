// This graph is attached to the user's chosen media element only.
// The device output deliberately stays silent, even during calibration.
class Soundtrack extends AudioWorkletProcessor {
  constructor() {
    super()
    this.n = 0
    this.cue = -1
    this.port.onmessage = (e) => {
      this.cue = e.data === 'cue' ? 0 : -1
    }
    this.allocate()
  }
  allocate() {
    this.left = new Int16Array(4608)
    this.right = new Int16Array(4608)
  }
  process(inputs, outputs) {
    const source = inputs[0]
    const left = source[0]
    const right = source[1] || left
    const tenth = sampleRate / 10
    for (let i = 0; i < outputs[0][0].length; i++) {
      if (this.cue >= 0) {
        const k = this.cue % tenth
        const hz = this.cue < tenth ? 740 : 990
        const level = 4400 * Math.min(1, k / 400, (tenth - k) / 400)
        this.left[this.n] = this.right[this.n] = level * Math.sin((2 * Math.PI * k * hz) / sampleRate)
        if (++this.cue >= 2 * tenth) this.cue = -1
      } else {
        this.left[this.n] = left ? Math.min(32767, Math.max(-32768, 32768 * left[i])) : 0
        this.right[this.n] = right ? Math.min(32767, Math.max(-32768, 32768 * right[i])) : 0
      }
      if (++this.n === this.left.length) {
        this.port.postMessage([this.left, this.right], [this.left.buffer, this.right.buffer])
        this.allocate()
        this.n = 0
      }
    }
    return true
  }
}
registerProcessor('soyes-soundtrack', Soundtrack)
