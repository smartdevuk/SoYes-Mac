// Construct the ICNS resource from the same original vector as the app.
const fs = require('node:fs')
const { Resvg } = require('@resvg/resvg-js')
const svg = fs.readFileSync('web/logo.svg', 'utf8').replace('0 0 64 64', '-6 -6 76 76')
function block(type, body) {
  const h = Buffer.alloc(8)
  h.write(type, 0)
  h.writeUInt32BE(body.length + 8, 4)
  return Buffer.concat([h, body])
}
const slots = { icp4:16, icp5:32, icp6:64, ic07:128, ic08:256, ic09:512, ic10:1024,
                ic11:32, ic12:64, ic13:256, ic14:512 }
const entries = Object.entries(slots).map(([type,size]) => {
  const image = new Resvg(svg,{fitTo:{mode:'width',value:size}}).render().asPng()
  return block(type,image)
})
fs.writeFileSync(process.argv[2],block('icns',Buffer.concat(entries)))
