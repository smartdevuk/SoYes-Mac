"""Browser video plumbing. No discovery and no real speaker traffic.

Set SOYES_VIDEO to a generated 12 s MP4 with a 480 Hz audio tone.
Run via tests/browser.py film.py. FFmpeg decodes the captured MP3 for
independent checks of the cue, source sound, silence and resumption.
"""
import base64
import os
import sys
import array
import math
import subprocess
from screens import api,launch,root,sync_playwright
from playwright.sync_api import expect

chunks=[]
events=[]
issues=[]
def handle(route):
    op=route.request.url.split("/")[-1]
    q=route.request.post_data_json or {}
    if op.startswith("film."):
        events.append(op)
        if op=="film.open":
            assert set(q["members"])=={"r0","r1"}
            assert q["id"]=="r0"
        else:
            assert q["id"]=="demo"
        if op=="film.push":
            pcm=base64.b64decode(q['audio'],validate=True)
            assert 0<len(pcm)<16384
            chunks.append(pcm)
        return route.fulfill(json=dict(id="demo",ready=True))
    return api(route)

with sync_playwright() as p:
    b=p.webkit.launch() if os.getenv("SOYES_WEBKIT") else launch(p)
    w=b.new_page(viewport={"width":1440,"height":900},reduced_motion="reduce")
    w.on("pageerror",lambda ex:issues.append(str(ex)))
    w.on("console",lambda m:print(m.text[:180]) if m.type=="error" else None)
    w.set_default_timeout(6500)
    w.route("**/api/*",handle)
    def button(name):
        return w.get_by_role("dialog").get_by_role("button",name=name,exact=True)
    def position():
        return w.locator(".videoSync video").evaluate("v=>v.currentTime")
    def wait_for_position(check):
        for _ in range(50):
            if check(position()): return
            w.wait_for_timeout(100)
        raise AssertionError("Unexpected picture position "+str(position()))
    try:
        w.goto(sys.stdin.readline().strip())
        w.get_by_role("button",name="Speakers",exact=True).first.click()
        w.get_by_label("Choose a local video").set_input_files(os.environ["SOYES_VIDEO"])
        expect(button("Connect soundtrack")).to_be_enabled(timeout=16000)
        assert not events
        button("Connect soundtrack").click()
        expect(button("Measure")).to_be_enabled(timeout=16000)
        button("Measure").click()
        button("Play first cue").click()
        for i in range(3):
            expect(button("I hear it")).to_be_visible()
            w.wait_for_timeout(740)
            button("I hear it").click()
        choose=w.get_by_role("dialog").get_by_role("button",name="Use ",exact=False)
        expect(choose).to_contain_text("ms")
        initial=int(choose.inner_text().split()[1])
        button("Check timing").click()
        expect(button("Listen…")).to_be_disabled()
        expect(button("Now")).to_be_visible()
        expect(button("Check timing")).to_be_enabled()
        button("Later").click()
        expect(choose).to_contain_text(str(initial+50))
        button("Earlier").click()
        expect(choose).to_contain_text(str(initial))
        choose.click()
        slider=w.get_by_label("Picture delay in milliseconds")
        value=int(slider.input_value())
        assert 470<=value<=1400,value
        button("Picture 50 ms earlier").click()
        assert int(slider.input_value())==value-50
        button("Picture 50 ms later").click()
        assert int(slider.input_value())==value
        button("Play").click()
        w.wait_for_timeout(200)
        assert position()<.12
        wait_for_position(lambda p:p>1.5)
        assert w.locator(".videoSync video").evaluate("v=>v.muted")
        # User movement reveals the controls if the buffered start took a while.
        w.mouse.move(750,530)
        expect(w.locator(".movieControls")).to_have_css("pointer-events","auto")
        button("Pause").click()
        when=position()
        w.wait_for_timeout(value+550)
        stop=position()
        assert stop-when>.20,(stop,when)
        w.wait_for_timeout(400)
        assert abs(position()-stop)<.12, (position(),stop)
        w.get_by_label("Video position").press("Home")
        wait_for_position(lambda p:p<.2)
        button("Play").click()
        wait_for_position(lambda p:p>1.3)
        if os.environ.get("SOYES_CAPTURE_FILM"):
            w.screenshot(path=str(root/"docs"/"film.png"),animations="disabled")
        for width,height in ((1024,720),(1180,820),(1440,900)):
            w.set_viewport_size(dict(width=width,height=height))
            assert w.locator(".videoSync").evaluate("e=>e.scrollWidth<=innerWidth+1")
        w.mouse.move(790,540)
        button("Close video").click()
        w.wait_for_timeout(650)
        assert events[-1]=="film.close" and events.count("film.open")==1 and events.count("film.close")==1
        assert not issues,issues
        print("PASS cue, stored offset, picture delay, buffered pause, seek, resume and cleanup",len(chunks),"audio batches")
    except Exception:
        print("Issues",issues,"events",events[-5:])
        print(w.get_by_role("dialog").all_text_contents())
        print("Media support",w.evaluate("""() => {
          const v=document.querySelector('.videoSync video') || document.createElement('video')
          return {width:v.videoWidth,duration:v.duration,state:v.readyState,error:v.error?.code,
            message:v.error?.message,tracks:v.audioTracks?.length,mp4:v.canPlayType('video/mp4; codecs="avc1.42E01E, mp4a.40.2"'),
            audio:typeof window.AudioContext,worklet:typeof AudioWorkletNode}
        }"""))
        w.screenshot(path=str(root/"out"/"film-error.png"))
        raise
    finally:
        b.close()

audio=b''.join(chunks)
(root/"out"/"film-test.mp3").write_bytes(audio)
raw=subprocess.run(["ffmpeg","-loglevel","error","-i","pipe:0","-ac","1","-ar","8000","-f","s16le","pipe:1"],input=audio,capture_output=True,check=True).stdout
s=array.array("h",raw)
notes={480:0,740:0,990:0,0:0}
for start in range(0,len(s)-400,400):
    block=s[start:start+400]
    if max(map(abs,block))<100:
        notes[0]+=1
        continue
    freq=sum(1 for i in range(1,len(block)) if block[i-1]<=0<block[i])*20
    for hz in [480,740,990]:
        if abs(hz-freq)<=35:notes[hz]+=1
assert notes[480]>=50 and notes[740]>=4 and notes[990]>=4 and notes[0]>=40,notes
print("PASS decoded stereo soundtrack, silence, three taps and ear check",notes)
