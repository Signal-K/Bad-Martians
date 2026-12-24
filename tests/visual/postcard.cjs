// Exercise actual postcard host bridge, responsive dialog and PNG download.
// Run from repository root with Node and Chromium. This is a browser fixture,
// not a live production playthrough.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||'/usr/bin/chromium',args:['--no-sandbox']});
 try{
  const context=await browser.newContext({viewport:{width:390,height:844},acceptDownloads:true});
  const page=await context.newPage(); const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const index=await fs.readFile('web/index.html','utf8');
  const html=index.split('<script src="config.js">')[0]+'<script>window.HM_CONFIG={api:""};</script></body></html>';
  await page.route('https://postcard.test/',r=>r.fulfill({contentType:'text/html',body:html}));
  await page.goto('https://postcard.test/');
  await page.addScriptTag({path: 'web/progress-sync.js'});
  await page.addScriptTag({path: 'web/host.js'});
  await page.evaluate(()=>{
    document.getElementById('boot').hidden=true;
    window.haphazard.emit('rover_postcard',JSON.stringify({version:1,date:'2026-12-24',name:'Frost Crab',mission:'Frozen Track',body:'Mars',stars:3,score:284,time:33.5,design:{cells:[
      {X:0,Y:0,K:'motor'},{X:1,Y:0,K:'frame'},{X:2,Y:0,K:'wheel'},{X:1,Y:1,K:'mast'}
    ]}}));
  });
  const share=page.getByRole('button',{name:'Share postcard'});
  await share.waitFor();await page.waitForFunction(()=>!document.querySelector('#rover-postcard-dialog button').disabled);
  const size=await page.locator('#rover-postcard-dialog canvas').boundingBox();
  assert.ok(size.width>200&&size.x>=0&&size.x+size.width<=391);
  const output=path.resolve(process.env.POSTCARD_TEST_OUT||'test-results/visual/postcard');
  await fs.mkdir(output,{recursive:true});
  await page.screenshot({path:path.join(output,'phone-preview.png')});
  // Fixture browser support is not guaranteed; force the same download fallback
  // naturally used by desktops that have no native file-sharing API.
  await page.evaluate(()=>Object.defineProperty(navigator,'canShare',{value:()=>false}));
  const downloaded=page.waitForEvent('download');await share.click();
  const file=await downloaded;assert.match(file.suggestedFilename(),/martians-rover-2026-12-24\.png/);
  const dest=path.join(output,'postcard.png');await file.saveAs(dest);
  const b=await fs.readFile(dest);assert.equal(b.subarray(1,4).toString(),'PNG');assert.equal(b.readUInt32BE(16),720);assert.equal(b.readUInt32BE(20),960);assert.ok(b.length>5000);
  await page.getByRole('button',{name:'Close'}).click();assert.equal(await page.locator('#rover-postcard-dialog').count(),0);
  assert.deepEqual(errors,[]);console.log('Phone postcard preview and 720x960 PNG download passed');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
