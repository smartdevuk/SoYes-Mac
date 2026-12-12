"""End-to-end UI test against the actual desktop server, with generated audio in a disposable library."""
import os, subprocess, tempfile, sys, time, wave, struct, math, json
from pathlib import Path
from playwright.sync_api import sync_playwright,expect

def sound(folder,title):
    target=folder/(title+'.wav')
    with wave.open(str(target),'wb') as out:
        out.setparams((1,2,44100,0,'NONE','NONE'))
        out.writeframes(b''.join(struct.pack('<h',int(2300*math.sin(n*math.pi/170))) for n in range(44100))*25)

def run(w,executable,root):
    album=root/'Music'/'Example Band'/'A little noise'
    book=root/'Books'/'Narrator'/'Story'
    album.mkdir(parents=True);book.mkdir(parents=True)
    sound(album,'Field Study')
    sound(album,'Christmas Tree')
    sound(book,'01 - Beginning')
    proc=subprocess.Popen([executable,'-serve','-data',str(root/'Profile')],stdout=subprocess.PIPE,text=True)
    try:
        url=proc.stdout.readline().strip()
        assert url.startswith('http://127.0.0.1:')
        issues=[]
        w.on('pageerror',lambda exc:issues.append(str(exc)))
        w.on('console',lambda m:print(m.text[:130]) if m.type=='error' else None)
        w.set_default_timeout(8000)
        w.goto(url)
        btn=lambda name:w.get_by_role('button',name=name,exact=True).first
        nav=lambda name:w.locator('.nav button').filter(has_text=name).first.click()
        if os.getenv('SCREEN'):w.wait_for_timeout(550);w.screenshot(path='/tmp/start.png')
        nav('Settings');btn('Add music').click();btn('Add audiobooks').click()
        paths=w.get_by_label('Folder path')
        paths.first.fill(str(root/'Music'));paths.last.fill(str(root/'Books'))
        btn('Save & scan').click()
        expect(w.locator('.setup')).to_contain_text('2 songs · 1 chapter')
        print('PASS real server and folder scans')
        nav('Speakers');w.locator('.pc').click()
        nav('Music');btn('Songs').click()
        expect(w.locator('main .row')).to_have_count(2)
        w.locator('main .row .rowplay').first.click()
        expect(w.locator('footer button[title="Pause"]')).to_be_visible()
        expect(w.locator('footer .time').first).not_to_have_text('0:00')
        w.locator('footer button[title="Pause"]').click()
        expect(w.locator('footer button[title="Play"]')).to_be_visible()
        expect(w.locator('.wave')).to_have_attribute('title','Audio waveform')
        print('PASS real local audio and measured waveform')
        w.locator('.row .icon[title^="Options"]').first.click()
        btn('Add to playlist').click();btn('New playlist').click()
        w.get_by_role('dialog').locator('input').fill('Field recordings');btn('Create').click()
        nav('Playlists')
        expect(w.locator('main')).to_contain_text('Field recordings')
        nav('Audiobooks');w.locator('main .tile .face').first.click()
        btn('Play all').click()
        expect(w.locator('footer button[title="Bookmark position"]')).to_be_visible()
        w.locator('footer button[title="Bookmark position"]').click()
        nav('Recently played');expect(w.locator('main')).to_contain_text('Bookmarks')
        w.get_by_label('Search everything').fill('Field')
        expect(w.locator('main .row')).to_contain_text(['Field Study'])
        w.get_by_label('Search everything').fill('Christmas')
        expect(w.locator('main .row')).to_contain_text(['Christmas Tree'])
        print('PASS playlists, audiobook grouping, bookmarks, search')
        nav('Radio');btn('Stream URL').click()
        w.get_by_role('dialog').locator('input').fill('Test station');btn('Next').click()
        w.get_by_role('dialog').locator('input').fill('https://example.com/test.mp3');btn('Save').click()
        expect(w.locator('main')).to_contain_text('Test station')
        w.wait_for_timeout(400);w.reload()
        nav('Favourites');expect(w.locator('main')).to_contain_text('Test station')
        nav('Playlists');expect(w.locator('main')).to_contain_text('Field recordings')
        nav('Settings');expect(w.locator('.setup')).to_contain_text('2 songs')
        print('PASS station saves and reload persistence')
        assert not issues,issues
    except Exception:
        w.screenshot(path=str(root.parent/'soyes-smoke-failure.png'))
        print('Failure screenshot at',root.parent/'soyes-smoke-failure.png')
        print(w.locator('body').inner_text()[:1000])
        print(issues)
        raise
    finally:
        proc.terminate();proc.wait(timeout=5)

if __name__=='__main__':
    with tempfile.TemporaryDirectory() as d,sync_playwright() as p:
        browser=p.chromium.launch(executable_path=os.environ.get('CHROME_BIN'),args=['--no-sandbox','--autoplay-policy=no-user-gesture-required'])
        w=browser.new_page(viewport={'width':1440,'height':900})
        # Never send a discovery packet from this test. Leave all file and playback requests intact.
        w.route('**/api/discover',lambda r:r.fulfill(status=400,json={'error':'No Sonos system connected in test'}))
        w.route('**/api/rooms',lambda r:r.fulfill(json=[]))
        run(w,sys.argv[1],Path(d))
        browser.close()
