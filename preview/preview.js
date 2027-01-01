'use strict';
(() => {
 const owner='https://takeon-scene-lab.liam333445.chatgpt.site';
 const qa=window.TAKEON_PREVIEW_QA_ORIGIN==='http://127.0.0.1:8879'?'http://127.0.0.1:8879':null;
 const origins=new Set([owner,...(qa?[qa]:[])]);
 let peer=null,active=null,booted=false,queued=null;
 const status=document.getElementById('previewStatus'),wait=document.getElementById('wait');
 const send=(type,fields={})=>{if(peer)parent.postMessage({type,...fields},peer)};
 const idOK=s=>typeof s==='string'&&/^hm-(0[1-9]|1[0-9]|2[0-3])$/.test(s);
 const revOK=s=>typeof s==='string'&&/^[a-f0-9]{64}$/.test(s);
 const error=(levelId,revision,message)=>send('takeon-preview-error',{levelId,revision,message:String(message).slice(0,400)});
 const bridge=window.takeonHMPreview={
  ready(){booted=true;status.textContent='Waiting for a validated level from TakeOn…';send('takeon-preview-ready',{game:'hm',levelId:active?.levelId??'',revision:active?.revision??''});if(queued){let q=queued;queued=null;receive(q)}},
  result(levelId,revision,levelHash,terrainHash,length,samples){active={levelId,revision};wait.hidden=true;send('takeon-preview-result',{game:'hm',levelId,revision,status:'started',levelHash,terrainHash,length,samples,memoryOnly:true})},
  failed(levelId,revision,message){error(levelId,revision,message);if(!active){status.textContent='Preview could not start';wait.hidden=false}}
 };
 function receive(m){
  const levelId=typeof m.levelId==='string'?m.levelId:'',revision=typeof m.revision==='string'?m.revision:'';
  if(!idOK(levelId)||!revOK(revision)){error(levelId,revision,'Invalid level ID or revision');return}
  if(m.type==='takeon-preview-reset'){
   if(!booted||!active||active.levelId!==levelId||active.revision!==revision){error(levelId,revision,'No matching validated level');return}
   const e=bridge.reset(levelId,revision);if(e)error(levelId,revision,e);return;
  }
  if(!m.content||typeof m.content!=='object'||Array.isArray(m.content)||Object.keys(m).some(k=>!['type','levelId','revision','content'].includes(k))){error(levelId,revision,'Expected a complete inert TakeOn Level object');return}
  let raw;try{raw=JSON.stringify(m.content)}catch{error(levelId,revision,'Invalid JSON');return}
  if(new TextEncoder().encode(raw).length>32768){error(levelId,revision,'Level too large');return}
  if(!booted){queued=m;return}
  const e=bridge.request(levelId,revision,raw);if(e)error(levelId,revision,e);
 }
 window.addEventListener('message',event=>{
  if(event.source!==parent||parent===window||!origins.has(event.origin))return;
  let m=event.data;if(!m||typeof m!=='object')return;
  if(!['takeon-preview-request','takeon-preview-reset','takeon-preview-hello'].includes(m.type))return;
  if(peer&&peer!==event.origin)return;peer=event.origin;
  if(m.type==='takeon-preview-hello'){if(booted)send('takeon-preview-ready',{game:'hm',levelId:active?.levelId??'',revision:active?.revision??''});return}
  receive(m)
 });
 if(parent!==window&&document.referrer){try{let ref=new URL(document.referrer).origin;if(origins.has(ref))peer=ref}catch{}}
 (async()=>{try{const go=new Go();const response=await fetch('game.wasm.gz',{credentials:'same-origin'});if(!response.ok)throw Error('WASM unavailable');const compressed=!/gzip/i.test(response.headers.get('Content-Encoding')||'');const payload=compressed?new Response(response.body.pipeThrough(new DecompressionStream('gzip'))):response;const wasm=await WebAssembly.instantiate(await payload.arrayBuffer(),go.importObject);await go.run(wasm.instance)}catch(e){status.textContent='Preview runtime failed to load';send('takeon-preview-error',{levelId:'',revision:'',message:'Runtime unavailable'})}})();
})();
