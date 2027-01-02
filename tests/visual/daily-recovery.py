# Recovery regression adapted from PR #21 (b59172465fc12b9a6d0edc415184254f6a2a9e9d).
# Run only against an isolated no-backend guest build; see docs/review/jan2-source-recovery.md.
# Uses the authored January 1, 2027 calendar date and current Map C / 3-frame briefing.
from pathlib import Path
from playwright.sync_api import sync_playwright
import json,http.server,threading,sys,time,os
root=Path(sys.argv[1]); out=Path(sys.argv[2]); out.mkdir(parents=True,exist_ok=True)
# Fail closed rather than test against production-configured distribution.
config=(root/'config.js').read_text()
assert 'api: ""' in config and 'key: ""' in config, 'Build an isolated guest distribution with backend and analytics disabled.'
class H(http.server.SimpleHTTPRequestHandler):
 def log_message(self,*a): pass
 def __init__(self,*a,**kw):super().__init__(*a,directory=str(root),**kw)
s=http.server.ThreadingHTTPServer(('127.0.0.1',0),H);threading.Thread(target=s.serve_forever,daemon=True).start()
def snap(p,n): p.screenshot(path=str(out/(n+'.png')))
def tap(p,x,y): p.touchscreen.tap(x,y);p.wait_for_timeout(250)
def scene(p,name): p.wait_for_function('n => window.__scenes.at(-1)===n', arg=name,timeout=80000)
try:
 with sync_playwright() as pw:
  b=pw.chromium.launch(headless=True,executable_path=os.environ.get('CHROMIUM_PATH','/tmp/chromium'),args=['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader'])
  c=b.new_context(viewport={'width':844,'height':390},has_touch=True,is_mobile=True,device_scale_factor=1)
  c.route('**/*',lambda route: route.continue_() if route.request.url.startswith(f'http://127.0.0.1:{s.server_port}/') else route.abort())
  p=c.new_page();err=[];p.on('pageerror',lambda e:err.append(str(e)))
  p.add_init_script("""localStorage.setItem('hm.hm.progress',JSON.stringify({levels:{'1':{stars:1,score:100}},labels:{}}));let bridge;window.__scenes=[];Object.defineProperty(window,'haphazard',{configurable:true,get:()=>bridge,set:value=>{bridge=value;const emit=value.emit;value.emit=(event,payload)=>{if(event==='scene')window.__scenes.push(JSON.parse(payload).name);return emit(event,payload)}}});""")
  p.goto('http://127.0.0.1:'+str(s.server_port)+'/?scene=map',wait_until='domcontentloaded');p.wait_for_function("document.getElementById('boot').hidden",timeout=90000)
  scene(p,'map');snap(p,'01-map');print('MAP',flush=True)
  # Actual Map C header button, unlike old map footer.
  tap(p,601,30);scene(p,'daily');snap(p,'02-calendar');print('CALENDAR',flush=True)
  # Calendar current month, January 2027. Jan 1 was Friday (Monday-first offset 4).
  scale=390/540; ox=(844-960*scale)/2
  def xy(x,y): tap(p,ox+x*scale,y*scale)
  # Navigate back to January 2027 on subsequent test dates, without changing game missions.
  year, month=p.evaluate('() => [new Date().getFullYear(),new Date().getMonth()+1]')
  months=(year-2027)*12+month-1
  assert months>=0, 'The authored mission is not available yet.'
  for _ in range(months): xy(444,104)
  xy(28+4*82+39,164+24);snap(p,'03-selected')
  xy(776,416);scene(p,'daily-briefing');snap(p,'04-briefing-1')
  xy(770,483);snap(p,'05-briefing-2')
  xy(770,483);snap(p,'06-briefing-3')
  xy(770,483);scene(p,'build');snap(p,'07-builder')
  print('BRIEFING 3 frames to builder',flush=True)
  # Six connected components, placed via real blank-workshop tray and grid.
  for tx, gx, gy in [(250,403,166),(170,441,166),(170,478,166),(170,441,128),(490,478,128),(330,516,166)]:
   tap(p,tx,345);tap(p,gx,gy)
  snap(p,'08-starter')
  tap(p,690,345);scene(p,'launch');tap(p,678,362);scene(p,'run');snap(p,'09-drive')
  p.keyboard.down('d')
  try:scene(p,'result')
  finally:p.keyboard.up('d')
  snap(p,'10-result')
  progress=json.loads(p.evaluate("localStorage.getItem('hm.hm.progress')"));print('PROGRESS',progress.get('levels',{}).get('143'),progress.get('daily_completions',{}).get('2027-01-01'),flush=True)
  assert progress['levels']['143']['stars']>0
  assert '2027-01-01' in progress['daily_completions']
  xy(761,500);scene(p,'daily');snap(p,'11-calendar-completed')
  assert not err,err
  print('PASS date-specific daily completion, genuine guest input, back to calendar',flush=True)
  b.close()
finally:s.shutdown()
