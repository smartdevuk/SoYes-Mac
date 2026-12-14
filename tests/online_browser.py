"""Exercise YouTube search and the shared player against a fake speaker.

By default all results and media are local. SOYES_LIVE_VIDEO=1 opts into
a public Blender Foundation video. No real rooms or settings are used.
"""
import base64, os, sys, re, time
from pathlib import Path
from screens import api, launch, root, prefs, sync_playwright
from playwright.sync_api import expect

delay = int(os.getenv('SOYES_PICTURE_MS', '750'))
assert 0 < delay <= 7000
prefs.update(pictureDelay={'r0':1350}, webPictureDelay={'r0':delay})
live = os.environ.get('SOYES_LIVE_VIDEO') == '1'
errors, actions, chunks, queries = [], [], [], []
clip = root / 'web' / 'timing.mp4'
def handle(route):
    op = route.request.url.split('/')[-1]
    q = route.request.post_data_json or {}
    if op == 'film.youtube':
        queries.append(q['query'])
        if live:
            return route.continue_()
        if q['query'] == 'Big Buck Bunny Blender':
            return route.fulfill(json={'videos':[
                dict(title='Big Buck Bunny',author='Blender',duration='0:20',id='aqz-KE-bpKQ'),
                dict(title='A second result with a long title and punctuation <test>',author='Studio',duration='0:20',id='abcdefghijk')]})
        if q['query'].startswith('https://youtu.be/aqz-KE-bpKQ'):
            if queries.count(q['query']) == 1 and '?t=' not in q['query']:
                return route.fulfill(status=400,json={'error':'Transient stream failure.', 'retry':True})
            return route.fulfill(json={'movie':dict(key='demo',name='Blender test movie',author='Blender',quality='720p',
                                    start=3 if '?t=' in q['query'] else 0)})
        return route.fulfill(status=400,json={'error':'Try another public video.'})
    if op=='film.releaseVideo' and live:
        return route.continue_()
    if not op.startswith('film.'):
        return api(route)
    if op=='film.push':
        chunks.append(base64.b64decode(q['audio']))
        return route.fulfill(json={'ready':True, 'id':'mock'})
    if op!='film.tabStatus':
        actions.append((op,q))
    return route.fulfill(json={'id':'mock'} if op=='film.open' else {})

def local_track(route):
    data=clip.read_bytes()
    bounds=re.fullmatch(r'bytes=(\d+)-(\d*)',route.request.headers.get('range',''))
    headers={'Accept-Ranges':'bytes','Content-Type':'video/mp4'}
    if bounds:
        start,end=int(bounds[1]),int(bounds[2] or len(data)-1)
        end=min(end,len(data)-1)
        headers['Content-Range']=f'bytes {start}-{end}/{len(data)}'
        return route.fulfill(status=206,headers=headers,body=data[start:end+1])
    return route.fulfill(headers=headers,body=data)

with sync_playwright() as p:
    b=p.webkit.launch() if os.getenv("SOYES_WEBKIT") else launch(p)
    w=b.new_page(viewport={'width':1280,'height':800},reduced_motion='reduce')
    w.set_default_timeout(18000)
    w.add_init_script("""{
      const Original=window.Audio
      window.Audio=class extends Original{constructor(...args){super(...args);window.sound=this}}
    }""")
    w.on('pageerror',lambda e:errors.append(str(e)))
    w.route('**/api/*',handle)
    if not live:
        if not os.getenv("SOYES_WEBKIT"):
            w.route('**/movie/demo/*',local_track)
        w.route('https://i.ytimg.com/**',lambda route:route.fulfill(path=str(root/'web'/'night.webp')))
    def btn(name):return w.get_by_role('button',name=name,exact=True).first
    def shot(name):
        d=os.environ.get('SOYES_PLAYER_SHOTS')
        if d:
            Path(d).mkdir(exist_ok=True,parents=True)
            w.screenshot(path=str(Path(d)/(name+'.png')))
    def clocks():
        return w.evaluate("""()=>{const v=document.querySelector('.videoSync video')
            return [v?.currentTime,window.sound?.currentTime,v?.readyState,window.sound?.readyState,v?.videoWidth,v?.getVideoPlaybackQuality?.().totalVideoFrames]}""")
    def countdown(action):
        if delay < 2500: return
        number=w.locator('.syncDial.counting .syncReadout span').first
        expect(number).to_be_visible(timeout=18000)
        start=float(number.inner_text())
        assert delay/1000-.95 < start <= delay/1000,start
        w.wait_for_timeout(470)
        left=float(number.inner_text())
        assert .29 < start-left < 1.5,(start,left)
        assert w.locator('.videoSync video').evaluate('v=>v.paused')
        shot('online-count-'+action)
        print('Countdown',action,start,left,flush=True)
    try:
        w.goto(sys.stdin.readline().strip())
        if not live and os.getenv("SOYES_WEBKIT"):
            # WebKit hands media URLs to a process outside Playwright routing.
            # Only substitute the demo URLs. Use the real player and codecs.
            w.evaluate("""async()=>{
              const src=Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype,'src')
              const movie=URL.createObjectURL(await (await fetch('/timing.mp4')).blob())
              Object.defineProperty(HTMLMediaElement.prototype,'src',{...src,set(v){
                return src.set.call(this,/^[/]movie[/]demo[/](audio|video)$/.test(v) ? movie : v)
              }})
            }""")
        btn('Video').click()
        q=w.get_by_label('Search YouTube or paste a video link')
        expect(q).to_be_visible()
        w.mouse.move(1,1)
        w.wait_for_timeout(290)
        shot('input')
        q.fill('Big Buck Bunny Blender')
        q.press('Enter')
        choices=w.locator('.ytChoice')
        expect(choices.first).to_be_visible()
        assert not actions and w.locator('iframe').count()==0
        for width,height in [(930,610),(1440,900),(1200,790)]:
            w.set_viewport_size(dict(width=width,height=height))
            w.wait_for_timeout(280)
            assert w.locator('.filmPage').evaluate('el=>el.scrollWidth<=el.clientWidth+2')
            shot('search-'+str(width))
        if not live:
            choices.nth(1).click()
            expect(w.get_by_role('alert')).to_have_text('Try another public video.')
            assert not actions
        choices.filter(has_text='Big Buck Bunny').first.click()
        if not live:
            expect(btn('Try again')).to_be_visible()
            assert not actions
            btn('Try again').click()
        play=w.locator('.videoSync .btn.primary').filter(has_text='Play on')
        expect(play).to_be_enabled(timeout=22000)
        assert not actions
        expect(btn('Measure')).to_be_enabled()
        shot('confirm')
        if not live and not os.getenv('SOYES_WEBKIT'):
            # Simulate a host that defers Web Audio until a second click.
            w.evaluate("""()=>{
              const resume=AudioContext.prototype.resume
              AudioContext.prototype.resume=function(){
                this.suspend()
                return new Promise((resolve,reject)=>{
                  AudioContext.prototype.resume=function(){
                    const p=resume.call(this)
                    p.then(resolve,reject)
                    AudioContext.prototype.resume=resume
                    return p
                  }
                })
              }
            }""")
        # Simulate a video compositor holding animation callbacks while the
        # soundtrack starts. The counter must still follow the audio clock.
        if not live and delay>=2500:
            w.evaluate("""()=>{
                window.originalFrame=window.requestAnimationFrame
                window.requestAnimationFrame=callback=>document.querySelector('.syncDial.counting')
                    ? setTimeout(()=>callback(performance.now()),950) : window.originalFrame(callback)
            }""")
        play.click()
        if not live and not os.getenv('SOYES_WEBKIT'):
            expect(btn('Enable audio')).to_be_visible()
            assert not actions
            btn('Enable audio').click()
        expect(w.locator('.moviePlay')).to_contain_text('Pause',timeout=20000)
        countdown('play')
        if not live and delay>=2500:
            w.evaluate("()=>{window.requestAnimationFrame=window.originalFrame; delete window.originalFrame}")
        w.wait_for_function("()=>document.querySelector('.videoSync video').currentTime>1")
        expect(w.locator('.syncDial.counting')).to_be_hidden()
        w.wait_for_timeout(900)
        position,cursor,_,_,width,count=clocks()
        assert width and abs(cursor-position-delay/1000)<.5,clocks()
        assert len(chunks)>5 and any(len(set(b))>32 for b in chunks),'missing MP3'
        print('Playback',clocks(),len(chunks),'MP3 batches',flush=True)
        w.mouse.move(164,126)
        shot('playing')
        assert w.evaluate("document.querySelector('.movieStage').contains(document.activeElement)")
        w.keyboard.press('l')
        # Require a real jump. Natural playback should not pass the test.
        w.wait_for_function("()=>document.querySelector('.videoSync video').currentTime>11.5",timeout=3000)
        countdown('seek')
        w.wait_for_function('''()=>{const v=document.querySelector(".videoSync video")
                    return v.currentTime>11.5 && !v.paused && !window.sound.paused && !v.seeking &&
                      !window.sound.seeking && window.sound.currentTime-v.currentTime>.25}''')
        w.wait_for_timeout(250)
        expect(w.locator('.syncDial.counting')).to_be_hidden()
        position,cursor,*_=clocks()
        assert abs(cursor-position-delay/1000)<.52,clocks()
        print('Playing seek',clocks(),flush=True)
        if not os.getenv('SOYES_WEBKIT'):
            w.mouse.move(689,345)
            btn('Full screen').click()
            expect(btn('Exit full screen')).to_be_visible()
            w.wait_for_timeout(450)
            assert w.locator('.videoSync video').evaluate('v=>v.videoWidth>0 && v.clientWidth>=innerWidth-4')
            w.keyboard.press('Escape')
            expect(btn('Full screen')).to_be_visible()
        w.mouse.move(312,120)
        w.locator('.moviePlay').click()
        expect(w.locator('.moviePlay')).to_have_text('Play')
        w.keyboard.press('5')
        w.wait_for_function("""()=>{const v=document.querySelector('.videoSync video');return !v.seeking && !window.sound.seeking &&
                    Math.abs(v.currentTime-v.duration/2)<.35 && Math.abs(window.sound.currentTime-v.duration/2)<.35}""")
        expect(w.locator('.syncDial.counting')).to_be_hidden()
        print('Seek',clocks(),flush=True)
        btn('Measure').click()
        expect(btn('Play first cue')).to_be_visible()
        shot('measure')
        btn('Play first cue').click()
        cue = int(os.getenv("SOYES_CUE_MS","450"))
        for i in range(3):
            w.wait_for_function("()=>document.querySelector('.cue .primary')?.textContent.trim()==='I hear it'")
            w.locator('.cue .primary').evaluate('(btn,ms)=>new Promise(done=>setTimeout(()=>{btn.click();done()},ms))', cue)
        use=w.get_by_role('button',name=re.compile('^Use [0-9]+ ms'))
        expect(use).to_be_visible()
        measured=int(use.inner_text().split()[1])
        use.click()
        bar=w.get_by_label('Picture delay in milliseconds')
        expect(bar).to_have_attribute('max','7000')
        assert abs(measured-min(cue-180,7000))<320 and int(bar.input_value())==measured, measured
        print('Accepted three-cue measurement',measured,'ms',flush=True)
        btn('Close video').click()
        expect(choices.first).to_be_visible()
        assert len(w.context.pages)==1
        q.fill('https://youtu.be/aqz-KE-bpKQ?t=3')
        q.press('Enter')
        expect(play).to_be_enabled(timeout=20000)
        w.wait_for_function("()=>{const v=document.querySelector('.videoSync video');return !v.seeking && Math.abs(v.currentTime-3)<.18}")
        assert sum(op=='film.open' for op,_ in actions)==1
        btn('Measure').click()
        expect(btn('Play first cue')).to_be_enabled()
        btn('Cancel').click()
        expect(w.locator('.moviePlay')).to_have_text('Play')
        btn('Close video').click()
        w.wait_for_timeout(350)
        assert sum(op=='film.open' for op,_ in actions)==sum(op=='film.close' for op,_ in actions)==2
        assert sum(op=='film.releaseVideo' for op,_ in actions)==(0 if live else 2)
        assert not errors,errors
        print('PASS', 'live' if live else 'fixture', 'search, selection, room confirmation, play, delay, active and paused seek, Measure, timestamp, release')
    except Exception:
        print('UI',w.locator('.videoSync, .videoError').all_inner_texts()[:2],clocks(),errors[-2:],flush=True)
        shot('failure')
        raise
    finally:
        b.close()
