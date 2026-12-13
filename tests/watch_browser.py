"""Run by TestWatchBrowser in a fresh, headless profile with no real speakers."""
import os
import statistics
import sys
from playwright.sync_api import sync_playwright

url = sys.stdin.readline().strip()
real = os.environ.get('SOYES_TEST_CHROME_TAB') == '1'
title = 'SoYes generated tab TESTONLY'
# Render the low 16 bits of a millisecond clock. Unlike a CSS animation, this
# gives us the actual age of each decoded frame on the canvas.
generator = r"""
function generate(actual) {
 const c=document.createElement('canvas')
 c.width=640;c.height=360
 const g=c.getContext('2d')
 if(actual){
    document.body.style='padding:0;margin:0;overflow:hidden'
    c.style='width:100vw;height:100vh'
    document.body.replaceChildren(c)
 }
 function frame(){
   const n=Date.now()
   for(let i=0;i<16;i++){
     g.fillStyle=(n & (1<<i))?'white':'black'
     g.fillRect(i*40,0,40,360)
   }
 }
 frame()
 window.sourceTimer=setInterval(frame,33)
 const ctx=window.tone=new AudioContext()
 const tone=ctx.createOscillator(), gain=ctx.createGain()
 tone.frequency.value=440
 gain.gain.value=actual?0:0.14
 window.testOscillator=gain
 tone.connect(gain)
 const dest=actual?ctx.destination:ctx.createMediaStreamDestination()
 gain.connect(dest)
 tone.start()
 ctx.resume()
 if(actual)return
 const stream=c.captureStream(30)
 stream.addTrack(dest.stream.getAudioTracks()[0])
 return stream
}
"""
mock = r"""
window.pick='reject'
window.allTracks=[]
Object.defineProperty(navigator.mediaDevices,'getDisplayMedia',{value:async options=>{
 if(options.video.displaySurface!=='browser'||options.systemAudio!=='exclude'||!options.audio.suppressLocalAudioPlayback)throw Error('unsafe picker')
 if(window.pick==='reject')throw new DOMException('cancel','NotAllowedError')
 const stream=generate(false)
 const track=window.testTrack=stream.getVideoTracks()[0]
 Object.defineProperty(track,'getSettings',{value:()=>({displaySurface:window.pick==='window'?'window':'browser'})})
 if(window.pick==='silent'){
   const a=stream.getAudioTracks()[0]
   a.stop();stream.removeTrack(a)
 }
 window.allTracks.push(...stream.getTracks())
 return stream
}})
"""
read_age = """() => {
 const c=document.querySelector('canvas'), ctx=c.getContext('2d')
 const rgb=ctx.getImageData(0,c.height>>1,c.width,1).data
 let v=0
 for(let i=0;i<16;i++)if(rgb[Math.floor((i+.5)*c.width/16)*4]>130)v+=1<<i
 return (Date.now()-v+65536)%65536
}"""

def measure(w, wanted):
    ages = []
    for i in range(10):
        w.wait_for_timeout(61)
        ages.append(w.evaluate(read_age))
    age = statistics.median(ages)
    print('requested', wanted, 'ms, measured', age, 'ms', flush=True)
    assert wanted-70 < age < wanted+(280 if real else 170), ages

with sync_playwright() as p:
    args = []
    if real:
        args.append('--auto-select-tab-capture-source-by-title='+title)
    browser = p.chromium.launch(executable_path=os.environ.get('CHROME_BIN'), headless=True, args=args,
        ignore_default_args=['--mute-audio', '--disable-background-timer-throttling',
        '--disable-renderer-backgrounding', '--disable-backgrounding-occluded-windows'] if real else [])
    context = browser.new_context(viewport={'width': 960, 'height': 540})
    if real:
        source = context.new_page()
        source.set_content('<title>'+title+'</title><body><button>Start clock</button></body>')
        source.evaluate('()=>{'+generator+';document.querySelector("button").onclick=()=>generate(true)}')
        source.get_by_role('button',name='Start clock').click()
    w = context.new_page()
    w.set_default_timeout(10000)
    if not real:
        w.add_init_script(generator+mock)
    else:
        w.add_init_script("""const openTab=navigator.mediaDevices.getDisplayMedia.bind(navigator.mediaDevices)
        navigator.mediaDevices.getDisplayMedia=async o=>(window.testStream=await openTab(o))""")
    errors = []
    w.on('pageerror', lambda err: errors.append(str(err)))
    w.goto(url)
    choose = w.get_by_role('button', name='Choose a tab with sound')
    choose.wait_for()
    if os.environ.get("SOYES_TAB_SHOT"):
        w.set_viewport_size(dict(width=1240,height=820))
        w.evaluate("document.fonts.ready")
        w.screenshot(path=os.environ["SOYES_TAB_SHOT"],animations='disabled')
        w.set_viewport_size(dict(width=960,height=540))
    assert '#' not in w.url
    other = context.new_page()
    other.goto(url)
    other.get_by_text('Open a fresh player').wait_for()
    other.close()
    if not real:
        for kind, message in (('reject','No tab shared'),('window','Choose a single browser tab'),('silent','Share tab audio')):
            w.evaluate('v=>window.pick=v',kind)
            choose.click()
            w.get_by_role('alert').filter(has_text=message).wait_for()
            assert w.evaluate("allTracks.every(t=>t.readyState==='ended')")
            w.evaluate("clearInterval(window.sourceTimer);window.tone?.close()")
        w.evaluate("window.pick='tab'")
    choose.click()
    if real:
        # Chrome can switch to the shared source. As in the instructions,
        # return to the player tab before operating its controls.
        w.wait_for_timeout(1400)
        w.bring_to_front()
        muted=w.evaluate("!!window.testStream?.getAudioTracks()[0]?.getSettings().suppressLocalAudioPlayback")
        assert muted, 'Source audio must be suppressed before starting the test signal'
        print('test tone',source.evaluate("tone.state"),flush=True)
        source.evaluate("testOscillator.gain.value=.14")
    try:
        w.locator('.live').filter(has_text='Live').wait_for(timeout=18000)
        w.locator("canvas[width]:not([width='1'])").wait_for()
    except Exception:
        print(w.locator('body').inner_text()[:600], errors)
        raise
    delay = w.get_by_label('Picture delay in milliseconds')
    assert delay.get_attribute('max') == '3000' and delay.input_value()=='750'
    measure(w,750)
    # No element inside the player owns the keyboard when the picker closes.
    w.evaluate("document.activeElement.blur()")
    w.keyboard.press('f')
    w.locator('main:fullscreen').wait_for()
    w.keyboard.press('f')
    w.locator('main:fullscreen').wait_for(state='detached')
    w.keyboard.press('Equal')
    assert delay.input_value()=='800'
    w.keyboard.press('Minus')
    assert delay.input_value()=='750'
    w.get_by_role('button',name='Check timing').click()
    box=w.get_by_role('dialog',name='Check timing')
    box.wait_for()
    assert w.evaluate('document.querySelector("dialog").matches(":modal")')
    w.evaluate("""() => {
        const ring=document.querySelector('.ring')
        window.pulseMs=null
        document.querySelector('dialog button.start').addEventListener('click',() => {
          const begin=performance.now()
          const ob=new MutationObserver(() => {
            if(!ring.classList.contains('pulse'))return
            window.pulseMs=performance.now()-begin
            ob.disconnect()
          })
          ob.observe(ring,{attributes:true})
        },{once:true})
    }""")
    box.get_by_role('button',name='Play test note').click()
    assert box.get_by_role('button',name='Ring first').is_disabled()
    box.locator(".ring.pulse").wait_for()
    timing=w.evaluate("window.pulseMs")
    assert 720 <= timing <= 930, timing
    print('Check timing pulse',round(timing,1),'ms',flush=True)
    if os.environ.get('SOYES_TIMING_SHOT'):
        w.screenshot(path=os.environ['SOYES_TIMING_SHOT'])
    box.get_by_role('button',name='Ring first').click()
    assert delay.input_value()=='800'
    box.get_by_role('button',name='Sound first').click()
    assert delay.input_value()=='750'
    box.get_by_role('button',name='Done').click()
    box.wait_for(state='hidden')
    delay.fill('3000')
    assert w.get_by_label('Picture 50 ms later').is_disabled()
    w.keyboard.press('Equal')
    assert delay.input_value()=='3000'
    w.wait_for_timeout(3300)
    measure(w,3000)
    w.mouse.move(320,440)
    w.get_by_label('Picture 50 ms earlier').click()
    assert delay.input_value()=='2950'
    delay.fill('0')
    w.keyboard.press('Minus')
    assert delay.input_value()=='0'
    w.wait_for_timeout(1400)
    measure(w,0)
    w.get_by_label('Full screen').click()
    try:
        w.get_by_label('Exit full screen').wait_for(timeout=3000)
    except Exception:
        print(w.locator('body').inner_text()[:500], w.evaluate('[document.hasFocus(),document.visibilityState]'), errors)
        raise
    assert w.evaluate("document.fullscreenElement===document.querySelector('main')")
    measure(w,0)
    w.get_by_label('Exit full screen').click()
    if real:
        source.evaluate("testOscillator.gain.value=0")
    with w.expect_response(lambda r:r.url.endswith('/stop') and r.ok):
        if real:
            w.get_by_role('button',name='Stop sharing').click()
        else:
            w.evaluate("window.testTrack.dispatchEvent(new Event('ended'))")
    choose.wait_for()
    if not real:
        assert w.evaluate("allTracks.every(t=>t.readyState==='ended')")
    assert w.evaluate("document.querySelector('canvas').width===1")
    assert not errors, errors
    print('PASS', 'Chrome tab' if real else 'synthetic MediaStream', 'delay, controls and shutdown')
    browser.close()
