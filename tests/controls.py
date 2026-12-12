"""Check the complete UI's command wiring against the offline screenshot fixture."""
from screens import api,launch,sync_playwright,rooms,levels
import sys
from playwright.sync_api import expect
calls=[]
def observe(route):
 op=route.request.url.split('/')[-1]
 calls.append((op,route.request.post_data_json))
 api(route)

with sync_playwright() as p:
 b=launch(p);w=b.new_page(viewport={'width':1540,'height':935},reduced_motion='reduce')
 w.set_default_timeout(4500)
 issues=[]
 w.on('pageerror',lambda exc:issues.append(str(exc)))
 w.route('**/api/*',observe)
 w.goto(sys.stdin.readline().strip())
 def button(label):return w.get_by_role('button',name=label,exact=True).first
 def check(op,**kwargs):
  w.wait_for_timeout(360)
  assert any(o==op and all(q.get(k)==v for k,v in kwargs.items()) for o,q in calls),(op,kwargs,[o for o,_ in calls[-12:]])
 button('Group Office with Living Room').click();check('join',id='r2',target='r0')
 button('Ungroup Office').click();check('leave',id='r2')
 button('Group & move').click()
 w.get_by_role('dialog').get_by_title('Hand off from Living Room to Office').click()
 check('move',id='r0',target='r2')
 w.keyboard.press('Escape')
 w.locator('.mix').first.click();check('start')
 assert any(op=='catalog.list' and q.get('parent')=='mix0' and q.get('limit')==24 for op,q in calls)
 w.locator('.transport button[title="Pause"]').click();check('pause')
 w.locator('.railrooms input').first.press('ArrowRight');check('volume',value=33)
 button('Full queue').click()
 w.locator('main .row').first.get_by_title('Move down').click()
 check('queueMove',index=1,to=2,update=1)
 w.locator('main .row').last.get_by_title('Remove track').click();check('queueRemove')
 w.locator('main .row .miniTrack').first.click();check('queueJump',index=1)
 w.keyboard.press('Meta+k')
 expect(w.get_by_label('Search everything')).to_be_focused()
 assert not issues,issues
 print("PASS room, handoff, volume, queue, transport and Quick Play controls")
 b.close()
