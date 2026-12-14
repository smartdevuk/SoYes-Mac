"""Exercise long picture delays against local media and simulated rooms.
Run with tests/browser.py countdown.py. No account or network media needed.
"""
import os
import re
import sys
from pathlib import Path
from playwright.sync_api import expect
from screens import api,launch,prefs,sync_playwright

prefs.update(pictureDelay={'r0':5400})
events,errors=[],[]
def handle(route):
    op=route.request.url.split('/')[-1]
    if op.startswith('film.'):
        if op!='film.push':
            events.append(op)
        return route.fulfill(json={'id':'mock','ready':True})
    return api(route)

with sync_playwright() as tools:
    b=tools.webkit.launch() if os.getenv("SOYES_WEBKIT") else launch(tools)
    w=b.new_page(viewport={'width':1366,'height':768})
    w.set_default_timeout(12000)
    w.on('pageerror',lambda err:errors.append(str(err)))
    w.route('**/api/*',handle)
    w.add_init_script("""{
      const AudioBase=window.Audio
      window.Audio=class extends AudioBase{constructor(...args){super(...args);window.sound=this}}
      // Keep timing diagnostics independent of the player clock. Media time
      // can stall on an overloaded test machine while wall time continues.
      window.trace=[]
      // Compare against the first advancing media cursor, not the
      // "playing" event. A headless output device may start late.
      window.watchMotion=(origin)=>{
        window.startedAt=null
        clearInterval(window.probe)
        window.probe=setInterval(()=>{
          if(!window.sound.paused && window.sound.currentTime>origin+.003){
            window.startedAt=performance.now()
            clearInterval(window.probe)
          }
        },12)
      }
      function sample(){
        const a=window.sound,v=document.querySelector('.videoSync video')
        if(!a||!v)return
        window.trace.push([Math.round(performance.now()),Math.round(a.currentTime*1000),
          Math.round(v.currentTime*1000),a.paused,v.paused,a.readyState,
          document.querySelector('.syncReadout span')?.innerText])
        if(window.trace.length>65)window.trace.shift()
      }
      setInterval(sample,250)
      document.addEventListener('play',e=>{
        if(e.target.tagName==='VIDEO'){sample();window.videoPlay=performance.now()}
      },true)
    }""")
    dial=w.locator('.syncDial.counting')
    number=dial.locator('.syncReadout span').first
    picture=w.locator('.videoSync video')
    play=w.locator('.moviePlay')
    def btn(name):return w.get_by_role('button',name=name,exact=True).first
    def shot(name):
        dest=os.getenv("SOYES_PLAYER_SHOTS")
        if dest:
            Path(dest).mkdir(exist_ok=True,parents=True)
            w.screenshot(path=Path(dest)/(name+'.png'))
    def read():
        expect(dial).to_be_visible()
        expect(number).to_have_text(re.compile(r'^[0-8][.][0-9]{3}$'))
        return float(number.inner_text())
    def deadline():
        return number.evaluate('el=>performance.now()+Number(el.innerText)*1000')
    def running(due=None,delay=0):
        w.wait_for_function("""()=>{const v=document.querySelector('.videoSync video')
            return !v.paused && !v.seeking && !window.sound.paused}""")
        expect(dial).to_be_hidden()
        if due is not None:
            error=w.evaluate("t=>window.videoPlay-t",due)
            print('Countdown to picture play event',round(error,1),'ms difference',flush=True)
            assert abs(error)<200,error
            lag=w.evaluate("()=>window.videoPlay-window.startedAt")
            print('First audio movement to picture play',round(lag,1),'ms',flush=True)
            assert abs(lag-delay)<160,lag
            # Also check steady-state sync once both decoders are playing.
            # Resizing the viewport above can briefly stall a WebKit decoder.
            w.wait_for_timeout(1400)
            assert picture.evaluate('v=>!v.paused && !window.sound.paused')
        return picture.evaluate('v=>window.sound.currentTime-v.currentTime')
    try:
        w.goto(sys.stdin.readline().strip())
        btn('Video').click()
        btn('Try the 20s clip').click()
        btn('Connect soundtrack').click()
        expect(play).to_be_enabled(timeout=20000)
        slider=w.get_by_label('Picture delay in milliseconds')
        expect(slider).to_have_attribute('max','8000')
        expect(slider).to_have_value('5400')
        expect(dial).to_be_hidden()
        w.evaluate('watchMotion(0)')
        play.click()
        a=read()
        assert 4.4<a<=5.4,a
        w.wait_for_timeout(460)
        z=read()
        assert .28<a-z<1.35,(a,z)
        assert picture.evaluate('v=>v.paused && v.currentTime<.12')
        shot('count-local')
        for width,height in [(1680,1010),(930,610),(740,440),(1366,768)]:
            w.set_viewport_size({'width':width,'height':height})
            box=dial.bounding_box()
            assert box and box['y']>0 and box['x']>0 and box['x']+box['width']<width
            assert box['y']+box['height']<w.locator('.filmTimeline').bounding_box()['y']
            shot('count-'+str(width))
        # Changing the delay uses the original sound start.
        old=read()
        slider.fill('7000')
        expect(slider).to_have_value('7000')
        w.wait_for_timeout(120)
        new=read()
        assert .85<new-old<1.75,(old,new)
        gap=running(deadline(),7000)
        assert 6.8<gap<7.45,gap
        print('PASS 5.4 s countdown, changed to 7 s, picture started',round(gap,3),'s behind audio',flush=True)

        slider.fill('5400')
        w.wait_for_timeout(300)
        bar=w.get_by_label('Video position')
        box=bar.bounding_box()
        def move(x):w.mouse.move(box['x']+box['width']*x,box['y']+box['height']/2)
        move(.17)
        w.mouse.down()
        move(.6)
        expect(dial).to_be_hidden()
        w.mouse.up()
        assert 4.4<read()<=5.4
        w.wait_for_timeout(560)
        shot('count-seek')
        old=read()
        w.keyboard.press('3')
        w.wait_for_function("()=>Math.abs(window.sound.currentTime-6)<.55")
        w.wait_for_timeout(160)
        assert read()>old
        assert abs(picture.evaluate('v=>v.currentTime')-6)<.18
        play.click()
        expect(dial).to_be_hidden()
        expect(play).to_have_text('Play')
        w.keyboard.press('2')
        w.wait_for_timeout(350)
        expect(dial).to_be_hidden()
        assert picture.evaluate('v=>v.paused && Math.abs(v.currentTime-4)<.18')
        w.evaluate('watchMotion(4)')
        play.click()
        assert read()>4.6
        if not os.getenv('SOYES_WEBKIT'):
            btn('Full screen').click()
            expect(btn('Exit full screen')).to_be_visible()
            expect(dial).to_be_visible()
            w.keyboard.press('Escape')
            expect(btn('Full screen')).to_be_visible()
        gap=running(deadline(),5400)
        assert 5.15<gap<5.85,gap
        print('PASS scrubbing, repeated seek, pause, paused seek and resume',round(gap,3),'s',flush=True)

        w.keyboard.press('5')
        expect(dial).to_be_visible()
        btn('Measure').click()
        expect(dial).to_be_hidden()
        btn('Cancel').click()
        slider.fill('0')
        w.keyboard.press('3')
        play.click()
        assert abs(running())<.4
        expect(dial).to_be_hidden()
        btn('Close video').click()
        w.wait_for_timeout(300)
        assert events.count('film.open')==events.count('film.close')==1 and not errors,(events,errors)
        print('PASS Measure cancels the countdown, zero delay and cleanup')
    except Exception:
        print("Wall time, audio, picture, paused states, ready state and dial",w.evaluate("window.trace?.slice(-36)"),flush=True)
        shot('count-failed')
        print('Unexpected player state',w.locator('.syncDial,.filmStatus,.moviePlay,.cue').all_inner_texts(),errors[-2:])
        raise
    finally:
        b.close()
