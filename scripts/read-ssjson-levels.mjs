import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';
import {readAuthoringJSON} from './vendor/ssjson/index.mjs';
const base=path.resolve(process.argv[2]??'.'),pin=JSON.parse(fs.readFileSync(new URL('./vendor/ssjson/PIN.json',import.meta.url)));
if(createHash('sha256').update(fs.readFileSync(new URL('./vendor/ssjson/index.mjs',import.meta.url))).digest('hex')!==pin.sha256)throw Error('Shared SSJSON parser integrity mismatch');
const dir=path.join(base,'content/levels'),files=fs.readdirSync(dir).filter(n=>n.endsWith('.ssjson')).sort();
const result={};
for(const name of files){
 const id=name.slice(0,-7);
 const payload=readAuthoringJSON(fs.readFileSync(path.join(dir,name),'utf8'),{namespace:'hm',expectedKind:'level'});
 if(payload.id!==id)throw Error('Authoring file identity mismatch: '+id);
 result[id]=payload;
}
process.stdout.write(JSON.stringify(result));
