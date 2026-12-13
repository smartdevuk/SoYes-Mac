// The unmodified, separately bundled LAME encoder is replaceable at build time.
// @breezystack/lamejs (LGPL) · https://lame.sourceforge.io/
importScripts('/lamejs.iife.js')
let encoder
onmessage = ({ data }) => {
  if (data.rate) {
    encoder = new lamejs.Mp3Encoder(2, data.rate, 192)
    postMessage('ready')
    return
  }
  const encoded = encoder.encodeBuffer(data[0], data[1])
  // LAME returns signed bytes. btoa expects one unsigned byte per character.
  const bytes = new Uint8Array(encoded.buffer, encoded.byteOffset, encoded.byteLength)
  if (bytes.length) postMessage(btoa(String.fromCharCode(...bytes)))
}
