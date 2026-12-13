"""Create README captures with fictional listening data. No LAN devices are contacted."""
import sys, os, json
from pathlib import Path
from playwright.sync_api import sync_playwright
root=Path(__file__).resolve().parents[1]
def make(i,t,a,k='track',duration=240,**more):
 return dict(id='local_'+str(i),title=t,artist=a,artIndex=i,kind=k,duration=duration,**more)
song=make(8,'After Dark','Neon Atlas',duration=316,album='Nightfall')
mixes=[dict(kind='mix',title=t,id='mix'+str(j),container=True,track=j*789+1123) for j,t in enumerate(['Indie','Rock','Pop','Classical','UK indie','Christmas','All songs'])]
pod=make(9,'The Ghost Server','Packet Trace','episode',2880,uri='https://example.org/fictional.mp3')
station=make(10,'Pulse FM','Live radio','radio',0,uri='https://example.org/radio')
book=make(11,'The Last Horizon','Alex Sterling','book',600)
tracklist=[make(a,t,r,duration=d) for a,t,r,d in [(13,'Midnight Drive','Arc Meridian',253),(14,'Fading Light','Echo District',215),(15,'Undertow','Sea State',287),(12,'Ghosts of Kyoto','Signal Theory',225),(7,'Polychrome','Vanta',195),(0,'In the Static','Northern Lines',299),(6,'An Endless Summer','Maya Rivers',215),(1,'Overload','Horizon Club',214)]]
queue=[song]+tracklist
recent=[pod,station,make(13,'Night Shift','28 tracks','playlist',0,list=True,container=True),book,make(14,'Still Life','Echo District','album',0,container=True),make(12,'Ghosts of Kyoto','Signal Theory')]
rooms=[dict(name=n,coordinator='r0' if j<=1 else 'r'+str(j),volume=v,id='r'+str(j),online=True,mute=False) for j,(n,v) in enumerate([('Living Room',32),('Kitchen',24),('Office',18),('Bedroom',12)])]
levels={'bass':3,'treble':-1,'balance':0,'loudness':True,'trueplay':True,'led':True,'buttons':True,'speech':True,'night':False,'delay':0,'crossfade':True,'sleep':1680}
prefs=dict(history=recent,liked=[song,station],lists=[dict(id='local_13',title='Night Shift',items=tracklist)],progress={pod['uri']:734,book['id']:169},autoScan=False)
def page(items):
 return dict(items=items,total=len(items),update=1)
def api(route):
 req=route.request
 op=req.url.split('/')[-1]
 q=req.post_data_json or {}
 data={'load':prefs,'catalog.status':dict(roots=[{'kind':'track','path':'/Volumes/Music','share':'//NAS/Music'}],tracks=85342,albums=6232,books=182,scanning=False),
 'discover':rooms,'rooms':rooms,'status':dict(item=song,position=122,duration=316,volume=28,state='PLAYING',index=1,total=len(queue),mode='NORMAL',mute=False),
 'queue':page(queue),'browse':page([station,make(6,'Coast Radio','UK','radio'),make(7,'Frequency One','UK','radio'),make(5,'North FM','UK','radio')] if q.get('object')=='R:0/0' else []),
 'episodes':page([pod]),'podcasts':[dict(pod,kind='podcast',container=True,title='Packet Trace',artist='Signal Radio')],'episodeInfo':{'description':'Testing data.'},
 'admin.device':dict(model='Sonos Beam',name='Living Room',software='17.9.1',tv=True,lineIn=False,indexing=False,schedule='03:00'),
 'admin.alarms':dict(alarms=[dict(alarmId='1',room='r0',time='07:30:00',duration='01:00:00',repeat='WEEKDAYS',enabled=True,volume=15,grouped=False,uri='x-rincon-buzzer:0')]),'admin.settings':levels,
 'catalog.list':page(mixes if q.get('view')=='mixes' else [dict(i,container=True,kind='album') for i in queue] if q.get('view')=='albums' else queue)}.get(op,{})
 if op=='waveform':data=[int(29+abs(38*__import__('math').sin(j*0.17)+18*__import__('math').cos(j*81))) for j in range(300)]
 if op=="move":data=rooms
 if op=='join' or op=='leave':
  r=next(r for r in rooms if r['id']==q['id'])
  r['coordinator']=q.get('target') if op=='join' else r['id']
  data=rooms
 route.fulfill(json=data if data!=None else [],headers={'Cache-Control':'no-store'})
def launch(p):
 return p.chromium.launch(executable_path=os.environ.get('CHROME_BIN'),args=['--no-sandbox','--disable-dev-shm-usage'])
if __name__=='__main__':
 with sync_playwright() as p:
  b=launch(p);w=b.new_page(viewport=dict(width=1680,height=1010),reduced_motion='reduce')
  issues=[]
  w.on('pageerror',lambda e:issues.append(str(e)))
  w.on('console',lambda m:print(m.text[:200]) if m.type=='error' else None)
  w.add_init_script("window.webkit = {messageHandlers: {soyes: {postMessage() {}}}}")
  w.route('**/api/*',api)
  w.goto(sys.stdin.readline().strip());w.wait_for_timeout(550)
  def snap(name,actual=True):
   w.wait_for_timeout(300)
   w.screenshot(path=str(root/'docs'/(name+'.png')) if actual else str(root/'out'/(name+'.png')))
  snap('home')
  w.get_by_text('Group & move',exact=True).click(timeout=3000);snap('rooms');w.keyboard.press('Escape')
  for label,name in [('System','system'),('Music','music'),('Podcasts','podcasts'),('Radio','radio'),('Settings','settings'),('Home','large')]:
   w.get_by_text(label,exact=True).first.click(timeout=3000)
   if name=='settings':
    version=json.loads((root/'package.json').read_text(encoding='utf8'))['version']
    w.get_by_role('heading',name='SoYes '+version,exact=True).wait_for(timeout=3000)
   snap(name,name in ['system','settings'])
  for width,height in [(1280,720),(1920,1080),(2560,1440),(1024,720),(1366,680),(820,620)]:
   w.set_viewport_size(dict(width=width,height=height));snap(str(width),False)
   if height >= 680:
    assert w.locator('.nav nav').evaluate('n => n.scrollHeight<=n.clientHeight+1'), (width,height,'sidebar scroll')
   assert w.locator('body').evaluate('n => n.scrollWidth<=innerWidth+1'), (width,height,'horizontal overflow')
  b.close()
  assert not issues,issues
