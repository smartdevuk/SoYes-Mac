"""Real restricted session, fictional data from internal/party/browser_test.go."""
import json
import os
import sys
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

root = Path(__file__).resolve().parents[1]
session = json.load(sys.stdin)
issues = []
def open_role(browser, role, width, height):
    page = browser.new_page(viewport=dict(width=width,height=height), has_touch=True,
                            reduced_motion="reduce", locale="en-GB")
    page.on("pageerror",lambda err:issues.append(str(err)))
    page.on("console",lambda m: issues.append(m.text[:200]) if m.type=="error" and "400" not in m.text else None)
    page.set_default_timeout(8000)
    page.goto(session[role])
    expect(page.get_by_role("heading",name="After Dark")).to_be_visible()
    assert "#" not in page.url
    page.evaluate("document.fonts.ready")
    assert page.evaluate("document.fonts.check('700 24px Space')")
    return page

def fit(page, width, height):
    page.set_viewport_size(dict(width=width,height=height))
    page.wait_for_timeout(200)
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth+1"), (width,height)
    assert page.locator("header").bounding_box()["height"] < 125

def snap(page, name):
    if os.environ.get('SOYES_CAPTURE'):
        page.screenshot(path=str(root/"docs"/(name+".png")), animations="disabled")

with sync_playwright() as p:
    if os.environ.get("SOYES_WEBKIT"):
        browser=p.webkit.launch()
    else:
        browser=p.chromium.launch(executable_path=os.environ.get("CHROME_BIN"))
    guest = open_role(browser,"guest",390,844)
    assert guest.locator(".controls,.volume,.next").count()==0
    button=guest.locator(".track").filter(has_text="Midnight Drive")
    button.tap()
    expect(button).to_have_attribute("aria-pressed","true")
    expect(guest.locator(".heading span")).to_contain_text("2 votes")
    snap(guest,"guest")
    for title in ("Ghosts of Kyoto","Undertow"):
        button=guest.locator(".track").filter(has_text=title)
        button.tap()
        expect(button).to_have_attribute("aria-pressed","true")
    guest.locator(".track").filter(has_text="Fading Light").tap()
    expect(guest.get_by_role("alert")).to_contain_text("Three votes")
    search=guest.get_by_role("searchbox")
    search.fill("sea state")
    expect(guest.locator(".track")).to_have_count(1)
    guest.locator(".track").tap()
    expect(guest.locator(".heading span")).to_contain_text("1 vote left")
    search.fill("")
    fit(guest,320,590)
    guest.close()
    tablet=open_role(browser,"tablet",1180,820)
    assert tablet.locator(".next").count()==3
    snap(tablet,"tablet")
    for w,h in [(768,1024),(1024,600),(1366,1024),(820,1180),(375,812),(1024,768)]:
        fit(tablet,w,h)
        expect(tablet.get_by_role("button",name="Pause")).to_be_visible()
        if h<w:
            assert tablet.locator(".volume").evaluate("e=>e.getBoundingClientRect().bottom") <= h+1, (w,h,"volume")
    tablet.get_by_role("button",name="Show player only").tap()
    assert tablet.locator(".list").count()==0
    tablet.get_by_role("button", name="Show list").tap()
    tablet.get_by_role("button",name="Pause",exact=True).tap()
    expect(tablet.get_by_role("button",name="Play",exact=True)).to_be_visible(timeout=8000)
    tablet.get_by_role("button",name="Play",exact=True).tap()
    expect(tablet.get_by_role("button",name="Pause",exact=True)).to_be_visible(timeout=8000)
    slider=tablet.get_by_role("slider",name="Group volume")
    expect(slider).to_have_attribute("max","35")
    slider.press("ArrowRight")
    expect(tablet.locator(".volume b")).to_have_text("25",timeout=8000)
    tablet.get_by_role("button",name="Next",exact=True).tap()
    expect(tablet.get_by_role("heading",name="Polychrome",exact=True)).to_be_visible(timeout=8000)
    tablet.reload()
    expect(tablet.get_by_role("heading",name="Scan a new code")).to_be_visible()
    assert tablet.locator(".track,.controls").count()==0
    browser.close()
    assert not issues, issues
    print("Guest votes, vote limit, search, tablet playback, volume and link privacy passed.")
