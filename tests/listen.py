"""Exercise the desktop's new controls offline with fictional rooms and links."""
import sys, time
from playwright.sync_api import expect
from screens import launch, sync_playwright, rooms, api, tracklist, root, song

calls = []
session = {}
failures = []

def handle(route):
    global session
    req=route.request
    op=req.url.split("/")[-1]
    q=req.post_data_json or {}
    calls.append((op,q))
    if op=="status" and q.get("id") in ("r2","r3"):
        office=q["id"]=="r2"
        return route.fulfill(json=dict(item=tracklist[2 if office else 3],state="PLAYING" if office else "PAUSED_PLAYBACK",
            position=32,volume=18 if office else 12,duration=200))
    if op=="volume":
        # Rooms, never group volume, are quieted and restored separately.
        assert not q.get("group")
        next(r for r in rooms if r["id"]==q["id"])["volume"]=q["value"]
    if op=="catalog.get":
        return route.fulfill(json=[t for t in tracklist if t["id"] in q["ids"]])
    if op.startswith("party."):
        if op=="party.start":
            assert set(q["members"])=={"r0","r1"}
            assert len(q["tracks"])==8 and q["tablet"] and q["maxVolume"]==30
            session=dict(id="demo",now=dict(song,available=True),title="Night Shift",
                         room="Living Room + Kitchen",expires=int(time.time()*1000)+14400000,
                         guest="https://soyes.app/#listen-together",tablet="https://soyes.app/#tablet",
                         maxVolume=30,tracks=[dict(t,number=i+1,votes=max(0,7-i)) for i,t in enumerate(tracklist)])
        if op=="party.queue":
            assert q["session"]=="demo" and q["next"]
            session["tracks"][q["number"]-1]["queued"]=True
        if op=="party.stop":
            assert q["session"]=="demo"
            session={}
        return route.fulfill(json=session)
    return api(route)

with sync_playwright() as p:
    browser=launch(p)
    page=browser.new_page(viewport=dict(width=1680,height=1010),reduced_motion="reduce")
    page.on("pageerror",lambda e: failures.append(str(e)))
    page.route("**/api/*",handle)
    page.set_default_timeout(4500)
    page.goto(sys.stdin.readline().strip())
    def button(label):
        return page.get_by_role("button",name=label,exact=True).first
    def snap(name):
        if page.locator(".toast").is_visible():
            page.locator(".toast").click()
        page.locator("main").evaluate("e=>e.scrollTop=0")
        page.wait_for_timeout(360)
        page.screenshot(path=str(root/"docs"/(name+".png")))
    def levels():
        return [r["volume"] for r in rooms]
    def fit():
        for width,height in [(1024,720),(1280,720),(1680,1010)]:
            page.set_viewport_size(dict(width=width,height=height))
            page.wait_for_timeout(180)
            assert page.evaluate("document.documentElement.scrollWidth<=innerWidth+1")
            assert page.locator("main").first.evaluate("e=>e.scrollWidth<=e.clientWidth+2"), (width,height)
    try:
        button("Fit to time").click()
        page.get_by_label("Mix length").select_option("15")
        button("Preview").click()
        expect(page.locator(".fitMix b")).to_contain_text("Fit to time  ·")
        expect(page.locator("main .row").first).to_be_visible()
        snap("timed")
        fit()
        button("Home").click()
        button("Full queue").click()
        expect(page.locator("main .eta")).to_have_count(8)
        page.keyboard.press("v")
        expect(button("Restore")).to_be_enabled()
        assert levels()==[10,8,18,12]
        button("Restore").click()
        expect(button("Restore")).to_have_count(0)
        assert levels()==[32,24,18,12]
        button("Speakers").click()
        expect(page.locator(".groupCard")).to_have_count(3)
        snap("house")
        fit()
        button("Quiet for a moment").click()
        expect(button("Restore volume")).to_be_enabled()
        assert levels()==[10,8,18,12],levels()
        rooms[1]["volume"]=14
        button("Restore volume").click()
        expect(button("Quiet for a moment")).to_be_enabled()
        assert levels()==[32,14,18,12],levels()
        button("Scenes").click()
        button("Save this group").click()
        page.get_by_placeholder("Sunday breakfast").fill("Sunday breakfast")
        page.get_by_label("Living Room scene volume").press("ArrowLeft")
        page.locator(".sceneForm select").first.select_option(label="Night Shift · playlist")
        page.locator(".sceneForm select").nth(1).select_option(label="30 minutes")
        page.locator(".sceneForm input[type=checkbox]").check()
        snap("scene")
        fit()
        button("Save scene").click()
        page.get_by_title("Run Sunday breakfast").click()
        expect(page.get_by_role("dialog")).to_contain_text("Night Shift")
        button("Continue").click()
        page.wait_for_timeout(600)
        assert levels()==[31,14,18,12],levels()
        assert any(o=="start" and len(q["items"])==8 for o,q in calls)
        assert any(o=="admin.set" and q["key"]=="sleep" and q["value"]==1800 for o,q in calls)
        assert len([o for o,q in calls if o=="admin.set" and q["key"] in ("bass","treble")])==4
        page.get_by_title("Edit Sunday breakfast").click()
        page.get_by_title("Cancel scene").click()
        expect(page.get_by_title("Run Sunday breakfast")).to_be_visible()
        button("Listen together").click()
        expect(button("Start sharing")).to_be_disabled()
        page.get_by_label("Songs for voting").select_option(label="Playlist · Night Shift")
        page.locator(".together input[type=checkbox]").check()
        snap("sharing")
        fit()
        button("Start sharing").click()
        expect(page.get_by_text("Scan to vote",exact=True)).to_be_visible()
        button("Home").click()
        expect(button("Sharing")).to_be_visible()
        button("Sharing").click()
        expect(page.get_by_text("Scan to vote",exact=True)).to_be_visible()
        snap("together")
        fit()
        button("Remote").click()
        expect(page.get_by_text("Scan to control",exact=True)).to_be_visible()
        page.locator(".pickRow").first.get_by_text("Play next",exact=True).click()
        expect(page.locator(".pickRow").first).to_contain_text("Queued")
        button("End sharing").click()
        page.get_by_role("dialog").get_by_role("button",name="End sharing",exact=True).click()
        expect(button("Start sharing")).to_be_visible()
        expect(button("Sharing")).to_have_count(0)
        assert not failures, failures
        print("PASS queue times, whole house, selective restore, scenes, sharing and host approval")
    except Exception:
        print(failures, [o for o,_ in calls[-12:]])
        page.screenshot(path=str(root/"out"/"listen-error.png"))
        raise
    finally:
        browser.close()
