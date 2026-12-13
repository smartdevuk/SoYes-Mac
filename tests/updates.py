"""Manual, opt-in daily, failed checks and release links, without network calls."""
import json
import sys
from playwright.sync_api import expect
from screens import api, launch, root, sync_playwright, prefs

state = dict(prefs)
calls = []
links = []
version=json.loads((root/'package.json').read_text(encoding='utf8'))['version']
candidate=str(int(version.split('.')[0])+1)+'.0.0'
def route(r):
    op=r.request.url.split('/')[-1]
    if op=='load':
        return r.fulfill(json=state)
    if op=='save':
        state.update(r.request.post_data_json)
        return r.fulfill(json={})
    if op=='updates.check':
        assert r.request.post_data_json=={}
        calls.append(op)
        if len(calls)==1:
            return r.fulfill(json=version)
        if len(calls)==2:
            return r.fulfill(json=candidate)
        return r.fulfill(status=400,json={'error':'Couldn’t check GitHub. Try again later.'})
    if op=='updates.view':
        links.append(r.request.post_data_json)
        return r.fulfill(json=True)
    return api(r)

with sync_playwright() as p:
    b=launch(p)
    w=b.new_page(viewport=dict(width=930,height=610))
    errors=[]
    w.on('pageerror',lambda err:errors.append(str(err)))
    w.route("**/api/*",route)
    w.goto(sys.stdin.readline().strip())
    settings=w.locator('.nav button[title="Settings"]')
    settings.click()
    block=w.locator('.releaseBlock')
    expect(block.get_by_role('heading',name='SoYes '+version,exact=True)).to_be_visible()
    daily=block.get_by_role('checkbox')
    expect(daily).not_to_be_checked()
    w.wait_for_timeout(2700)
    assert not calls
    check=block.get_by_role('button',name='Check for updates')
    check.click()
    expect(block).to_contain_text('up to date')
    assert not links
    daily.check()
    assert daily.evaluate("el=>getComputedStyle(el).appearance==='none'")
    w.wait_for_timeout(220)
    assert state['checkUpdates'] and len(calls)==1
    state['updateInfo']['attempt']=1000
    w.reload()
    marker=settings.get_by_role('img',name='Update available')
    expect(marker).to_be_visible(timeout=6500)
    assert len(calls)==2 and not links
    settings.click()
    expect(block).to_contain_text(candidate+' is available')
    for width in [820,930,1024,1680]:
        w.set_viewport_size(dict(width=width,height=680))
        assert block.evaluate("el=>el.scrollWidth<=el.clientWidth+1")
    block.get_by_role('button',name='View '+candidate).click()
    w.wait_for_timeout(120)
    assert links==[{'version':candidate}]
    check.click()
    expect(block).to_contain_text('Try again later')
    expect(marker).to_be_visible()
    daily.uncheck()
    w.wait_for_timeout(150)
    assert not state['checkUpdates']
    state['updateInfo']['attempt']=1000
    w.reload()
    settings.click()
    w.wait_for_timeout(2800)
    assert len(calls)==3 and len(links)==1 and not errors, (calls,links,errors)
    b.close()
    print('PASS version, manual, daily, restart, offline, trusted release handoff and opt-out')
