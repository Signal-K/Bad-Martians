import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';
import {readAuthoringJSON,parseSSJSON} from './vendor/ssjson/index.mjs';
const base=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const read=p=>fs.readFileSync(path.join(base,p));
const sha=b=>createHash('sha256').update(b).digest('hex');
const pin=JSON.parse(read('scripts/vendor/ssjson/PIN.json'));
assert.equal(sha(read('scripts/vendor/ssjson/index.mjs')),pin.sha256,'parser pin drift');
const catalog=JSON.parse(read('takeon/daily-snapshot-catalog.json'));
assert.equal(catalog.length,50);
const expected=new Set();
for(const [dir,out,prefix,count] of [['game/data/missions','content/daily-missions','daily-',45],['game/data/daily_rotation','content/daily-rotation','rotation-',5]]){
 const names=fs.readdirSync(path.join(base,dir)).filter(n=>n.endsWith('.json')).sort();
 assert.equal(names.length,count);
 assert.deepEqual(fs.readdirSync(path.join(base,out)).filter(n=>n.endsWith('.ssjson')).sort(),names.map(n=>prefix+n.replace(/\.json$/,'.ssjson')));
 for(const name of names)expected.add(dir+'/'+name);
}
for(const item of catalog){
 assert.equal(item.status,'snapshot');
 assert.equal(item.namespace,'hm');
 assert.equal(item.originCommit,'be14ae5880bfb70b1f5851288a47803fcd9c7365');
 assert.ok(expected.delete(item.originPath),'duplicate or unexpected source');
 const raw=read(item.originPath),snap=read(item.path);
 assert.equal(sha(raw),item.sourceSha256,'source bytes drifted: '+item.id);
 assert.equal(sha(snap),item.snapshotSha256,'snapshot bytes drifted: '+item.id);
 const parsed=parseSSJSON(snap.toString());
 assert.equal(parsed.id,item.id);
 assert.equal(parsed.kind,'mission');
 assert.deepEqual(readAuthoringJSON(snap.toString(),{namespace:'hm',expectedKind:'mission'}),JSON.parse(raw),'runtime data differs: '+item.id);
 if(item.id.startsWith('daily-'))assert.equal(parsed.runtime.date,item.id.slice(6));
 else {assert.equal(parsed.playable,false);assert.equal(parsed.runtime.slot,Number(item.id.slice(9,11)));}
 assert.equal(parsed.availability,undefined,'do not infer UTC schedule from local calendar');
}
assert.equal(expected.size,0);
console.log('PASS: 45 dated + 5 rotation exact read-only SSJSON snapshots; source bytes, identity and payloads verified. Scheduling unchanged.');
