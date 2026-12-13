"""Exercise real decode, seeking, controls and desktop Video navigation with a mock speaker.

Run via tests/browser.py player.py after building the web assets and out/soyes-dev.
The built-in check clip supplies a predictable 20 second movie.
"""
import os
from pathlib import Path
import sys
import time
from screens import api, launch, root, sync_playwright
from playwright.sync_api import expect

calls = []
status = {}
issues = []
def handle(route):
    op = route.request.url.split('/')[-1]
    data = route.request.post_data_json or {}
    if op in ('volume','mute'):
        calls.append((op,data))
        return route.fulfill(json={})
    if not op.startswith('film.'):
        return api(route)
    if op=='film.tabStatus':
        return route.fulfill(json=status)
    if op!='film.push':
        calls.append((op,data))
    if op=='film.tab':
        status.update(room='Living Room + Kitchen',claimed=False,live=False)
        return route.fulfill(json={'opened':False,'url':'http://127.0.0.1:1/#fake'})
    if op=='film.tabStop':
        status.clear()
    return route.fulfill(json={'ready':True,'id':'test'})

with sync_playwright() as p:
    b=p.webkit.launch() if os.getenv("SOYES_WEBKIT") else launch(p)
    w=b.new_page(viewport={'width':1440,'height':900},reduced_motion='reduce')
    w.set_default_timeout(9000)
    w.add_init_script("""window.seeks=[];
      const dt=Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype,'currentTime');
      Object.defineProperty(HTMLMediaElement.prototype,'currentTime',{...dt,set(t){
        if(this.tagName==='AUDIO')window.seeks.push(t);dt.set.call(this,t)
      }})""")
    w.on('pageerror',lambda e:issues.append(str(e)))
    w.route('**/api/*',handle)
    def button(name):
        return w.get_by_role('button',name=name,exact=True).first
    def at(sec,tolerance=.17):
        for i in range(50):
            if w.evaluate("""([s,t])=>{const v=document.querySelector('.videoSync video');
                  return !v.seeking && Math.abs(v.currentTime-s)<t}""",[sec,tolerance]):
                return
            w.wait_for_timeout(48)
        raise AssertionError((sec,w.locator('.videoSync video').evaluate("v=>[v.currentTime,v.paused,v.seeking]")))
    def shot(name):
        if os.environ.get('SOYES_PLAYER_SHOTS'):
            w.screenshot(path=str(Path(os.environ['SOYES_PLAYER_SHOTS'])/(name+'.png')))
    def frame():
        return w.evaluate("""()=>{
          const v=document.querySelector('.videoSync video'), c=document.createElement('canvas')
          if(document.elementFromPoint(innerWidth/2,innerHeight/2)!==v)return 'covered'
          c.width=144;c.height=81
          const ctx=c.getContext('2d');ctx.drawImage(v,0,0,c.width,c.height)
          let lit=0
          const pix=ctx.getImageData(0,0,c.width,c.height).data
          for(let i=0;i<pix.length;i+=4) if(Math.max(pix[i],pix[i+1],pix[i+2])>80)lit++
          return lit>25?'visible':'empty'
        }""")
    try:
        w.goto(sys.stdin.readline().strip())
        button('Video').click()
        w.mouse.move(1,1)
        expect(button('Open video')).to_be_visible()
        w.evaluate('document.fonts.ready')
        for width,height in [(930,610),(1024,680),(1366,768),(1680,1010)]:
            w.set_viewport_size(dict(width=width,height=height))
            w.wait_for_timeout(225)
            assert w.locator('.filmPage').evaluate('el=>el.scrollWidth<=el.clientWidth+2')
            shot('video-'+str(width))
        query=w.get_by_label('Search YouTube or paste a video link')
        query.fill('synthwave music')
        button('Search YouTube').click()
        expect(button('Search YouTube')).to_be_enabled()
        assert calls[-1]==('film.youtube',{'query':'synthwave music'}), calls
        button('Open tab player').click()
        expect(button('Copy link')).to_be_visible()
        assert calls[-1][0]=='film.tab' and set(calls[-1][1]['members'])=={'r0','r1'}
        status.update(claimed=True,live=True)
        expect(button('Stop sharing')).to_be_visible()
        expect(button('Copy link')).to_have_count(0)
        button('Stop sharing').click()
        expect(button('Open tab player')).to_be_visible()
        assert calls[-1][0]=='film.tabStop'
        assert not any(op=='film.open' for op,_ in calls)
        button('Try the 20s clip').click()
        expect(button('Connect soundtrack')).to_be_enabled(timeout=15000)
        button('Connect soundtrack').click()
        expect(button('Play')).to_be_enabled(timeout=16000)
        w.get_by_label('Video room volume').fill('33')
        w.wait_for_timeout(350)
        assert ('volume',{'id':'r0','group':True,'value':33}) in calls,calls
        button('Mute video rooms').click()
        w.wait_for_timeout(200)
        assert ('mute',{'id':'r0','group':True,'value':True}) in calls,calls
        pos=w.get_by_label('Video position',exact=True)
        def drag(fraction):
            box=pos.bounding_box()
            y=box['y']+box['height']/2
            count=w.evaluate('seeks.length')
            w.mouse.move(box['x']+20,y)
            w.mouse.down()
            w.mouse.move(box['x']+box['width']*fraction,y,steps=16)
            at(20*fraction)
            assert w.evaluate('seeks.length')==count
            w.mouse.up()
            w.wait_for_timeout(150)
            assert w.evaluate('seeks.length')==count+1,w.evaluate('seeks')
            at(20*fraction)
        drag(.44)
        w.wait_for_timeout(2000)
        at(8.8)
        w.get_by_label('Choose subtitle file').set_input_files({
            'name':'captions.srt','mimeType':'text/plain',
            'buffer':b'1\n00:00:08,000 --> 00:00:09,999\nA <b>test</b> line\n\n'})
        expect(w.locator('.movieCaptions')).to_have_text('A test line')
        button('Hide subtitles').click()
        expect(w.locator('.movieCaptions')).to_have_count(0)
        button('Show subtitles').click()
        expect(w.locator('.movieCaptions')).to_have_text('A test line')
        button('Back 10 seconds').click()
        at(0)
        expect(w.locator('.movieCaptions')).to_have_count(0)
        button('Forward 10 seconds').click()
        at(10)
        w.keyboard.press('5')
        w.keyboard.press('j')
        w.keyboard.press('l')
        at(10)
        button('Fill screen').click()
        assert w.locator('.videoSync video').evaluate("v=>v.style.objectFit==='cover'")
        button('Fit video').click()
        button('Play').click()
        expect(button('Pause')).to_be_visible()
        w.wait_for_timeout(2500)
        button('Full screen').click()
        expect(button('Exit full screen')).to_be_visible()
        w.wait_for_timeout(320)
        assert frame()=='visible',frame()
        shot('player')
        w.keyboard.press('f')
        expect(button('Full screen')).to_be_visible()
        w.locator('.videoSync video').dblclick()
        expect(button('Exit full screen')).to_be_visible()
        assert frame()=='visible'
        w.keyboard.press('Escape')
        expect(button('Full screen')).to_be_visible()
        drag(.78)
        w.wait_for_timeout(510)
        at(15.6)
        w.keyboard.press('k')
        expect(button('Play')).to_be_visible()
        for digit in ['9','1','4','7','2']:
            w.keyboard.press(digit)
        at(4)
        w.wait_for_timeout(2200)
        at(4)
        button('Close video').click()
        expect(w.get_by_role('dialog',name='Video player')).to_have_count(0)
        assert not issues,issues
        assert [op for op,_ in calls].count('film.open')==1
        assert [op for op,_ in calls].count('film.close')==1
        print('PASS Video, YouTube search handoff, tab status, 4 layouts, clip, subtitles, fullscreen frames, drag and keyboard seeks')
    finally:
        b.close()
