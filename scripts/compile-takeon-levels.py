"""Compile the game-owned TakeOn Level/Action envelope to HM's existing v1 JSON.
Nothing executes from the documents. No runtime/network/production writes.
--check is a drift check; --write requires the native parser/validator binary.
"""
import argparse,copy,hashlib,json,math,subprocess,tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
IDENTITY_SHA='228ed2129603bbefe2dcd6c96b3533456f601179b6c3a185158d5a8a104bc355'
REGISTRY_SHA='eca8154da07a34a8ffa81dfd0f4a065c3ee937c405f43be89c86986573d90f47'
class CompileError(ValueError):pass
def fail(msg):raise CompileError(msg)
def unique(pairs):
 d={}
 for k,v in pairs:
  if k in d:fail('duplicate JSON field: '+k)
  d[k]=v
 return d
def read(path):
 return json.loads(path.read_text(),object_pairs_hook=unique,parse_constant=lambda x:fail('non-finite JSON '+x))
def exact(v,fields):
 if not isinstance(v,dict) or set(v)!=set(fields):fail('unexpected/missing fields '+', '.join(fields))
def val(v,s):
 k=s['kind']
 if k=='boolean':return type(v)is bool
 if k=='enum':return isinstance(v,str) and v in s['choices']
 if type(v) not in (int,float) or not math.isfinite(v):return False
 if k=='integer' and int(v)!=v:return False
 return k in ('number','integer') and s['min']<=v<=s['max']
def encode(d):return json.dumps(d,indent=2,ensure_ascii=False)+'\n'
def compile_level(level,identity,registry):
 exact(level,['id','sceneId','actions'])
 if level['id'] not in identity:fail('unknown campaign ID')
 m=identity[level['id']]
 if level['sceneId']!=m['sceneId']:fail('changed scene binding')
 d=copy.deepcopy(m['metadata'])
 actions=level['actions']
 if not isinstance(actions,list) or not 5<=len(actions)<=64:fail('invalid action count')
 world=None;mix={};gaps=[];features=[];ramps=[];samples=[];stage=0
 ranks={'configure-course':0,'material-mix':1,'gap':2,'terrain-feature':3,'ramp':4,'sample':5,'finish-level':6}
 for a in actions:
  exact(a,['operation','parameters']);op=a['operation'];p=a['parameters']
  if op not in registry['actions'] or op not in ranks:fail('unsupported operation '+str(op))
  spec=registry['actions'][op];exact(p,list(spec))
  if any(not val(p[k],s) for k,s in spec.items()):fail('invalid '+op+' parameter')
  rank=ranks[op]
  if rank<stage or stage==7:fail('actions must be ordered')
  if op=='configure-course':
   if world is not None or stage!=0:fail('configure exactly once, first')
   if p['hasGravity'] or p['gravity']!=0:fail('body gravity is frozen during pilot')
   world={'length':p['length'],'generator':{'seed':p['seed'],'hill':p['hill'],'traction':p['traction'],'mix':mix}}
   d['rules']['par']=p['par'];stage=1;continue
  if world is None:fail('missing course configuration')
  if op=='material-mix':
   if p['material'] in mix:fail('duplicate mix material')
   mix[p['material']]=p['weight']
  elif op=='gap':gaps.append(dict(p))
  elif op=='terrain-feature':
   if (not p['hasFriction'] and p['friction']!=0) or (not p['hasDrag'] and p['drag']!=0):fail('inconsistent optional feature fields')
   if p['type']!='quicksand' and (p['hasFriction'] or p['hasDrag']):fail('friction/drag only for quicksand')
   f={k:p[k] for k in ('type','at','width','height')}
   if p['hasFriction']:f['friction']=p['friction']
   if p['hasDrag']:f['drag']=p['drag']
   features.append(f)
  elif op=='ramp':
   if not p['hasFall'] and p['fall']!=0:fail('inconsistent fall')
   r={k:p[k] for k in ('at','rise','run')}
   if p['hasFall']:r['fall']=p['fall']
   ramps.append(r)
  elif op=='sample':samples.append(dict(p))
  elif op=='finish-level':
   if stage<5:fail('finish after objective')
   stage=7;continue
  stage=rank
 if stage!=7 or world is None or sum(mix.values())<=0 or not 1<=len(samples)<=8 or len(gaps)>6 or len(features)>16:fail('incomplete or excessive course')
 for key,l in [('gaps',gaps),('features',features),('ramps',ramps)]:
  if l:world[key]=l
 d['world']=world;d['markers']={'samples':samples};return d
def same_data(a,b):
 # Preserve exact old lexical numeric types only after proving semantic
 # equality with the SSJSON payload. Booleans never equal numeric 0/1.
 if type(a) in (int,float) and type(b) in (int,float):return a==b
 if type(a)!=type(b):return False
 if isinstance(a,dict):return set(a)==set(b) and all(same_data(a[k],b[k]) for k in a)
 if isinstance(a,list):return len(a)==len(b) and all(same_data(x,y) for x,y in zip(a,b))
 return a==b
def read_authoring_levels(root,ids):
 directory=root/'content/levels'
 mirrors=list(directory.glob('*.json'));sources=list(directory.glob('*.ssjson'))
 if {p.stem for p in mirrors}!=set(ids):fail('expected exactly 23 named compatibility files')
 if not sources:return None # exact old checkout compatibility
 if {p.stem for p in sources}!=set(ids):fail('expected exactly 23 authoritative SSJSON files')
 try:
  data=json.loads(subprocess.check_output(['node',str(root/'scripts/read-ssjson-levels.mjs'),str(root)],text=True),object_pairs_hook=unique)
 except (subprocess.CalledProcessError,OSError,json.JSONDecodeError) as error:fail('shared SSJSON parser failed: '+str(error))
 if set(data)!=set(ids):fail('SSJSON level IDs changed')
 return data
def compile_all(root,*,allow_mirror_update=False,mirror_updates=None):
 identity_path=root/'takeon/level-identity.json'
 if hashlib.sha256(identity_path.read_bytes()).hexdigest()!=IDENTITY_SHA:fail('campaign identity/legacy parts metadata is frozen')
 identity=read(identity_path);registry_path=root/'takeon/registry.json'
 if hashlib.sha256(registry_path.read_bytes()).hexdigest()!=REGISTRY_SHA:fail('operation registry is frozen during pilot')
 registry=read(registry_path)
 ids=[f'hm-{i:02}' for i in range(1,24)]
 if set(identity)!=set(ids):fail('campaign IDs changed')
 sources=read_authoring_levels(root,ids);out={}
 for i,n in enumerate(ids,1):
  mirror=read(root/'content/levels'/f'{n}.json')
  if mirror.get('id')!=n:fail('file identity mismatch')
  if sources is None:
   out[f'{i:02}.json']=compile_level(mirror,identity,registry);continue
  authored=sources[n]
  # Always compile the authoritative SSJSON through the actual domain
  # compiler, even if the compatibility mirror looks equivalent.
  compiled=compile_level(authored,identity,registry)
  if same_data(mirror,authored):
   # Original Python compiler preserved lexical 1.0 vs 1. Reuse that
   # representation only after both independently compiled data agree.
   legacy=compile_level(mirror,identity,registry)
   if not same_data(compiled,legacy):fail('SSJSON compiled runtime differs from mirror: '+n)
   compiled=legacy
  else:
   if not allow_mirror_update:fail('generated JSON mirror drift: '+n+'; compile --write with real validator')
   if mirror_updates is None:fail('mirror update destination required')
   mirror_updates[n]=authored
  out[f'{i:02}.json']=compiled
 return out
def main():
 p=argparse.ArgumentParser();g=p.add_mutually_exclusive_group(required=True);g.add_argument('--check',action='store_true');g.add_argument('--write',action='store_true');p.add_argument('--root',type=Path,default=ROOT);p.add_argument('--validator',type=Path);a=p.parse_args()
 root=a.root.resolve();mirror_updates={};out=compile_all(root,allow_mirror_update=a.write,mirror_updates=mirror_updates);target=root/'game/data/levels'
 if {f.name for f in target.glob('*.json')}!=set(out):fail('existing campaign ID set changed')
 changed=[n for n,d in out.items() if read(target/n)!=d]
 if a.write:
  if not a.validator:fail('--write requires the real HM validator compiled from cmd/takeonlevels')
  with tempfile.TemporaryDirectory() as td:
   temp=Path(td)
   for n,d in out.items():(temp/n).write_text(encode(d))
   subprocess.run([str(a.validator.resolve()),'-dir',str(temp)],check=True)
  for n in changed:
   dest=target/n; tmp=target/(n+'.tmp');tmp.write_text(encode(out[n]));tmp.replace(dest)
  # Only after the actual native validator passes, regenerate mirrors.
  for n,d in mirror_updates.items():
   dest=root/'content/levels'/f'{n}.json';tmp=dest.with_suffix('.json.tmp');tmp.write_text(encode(d));tmp.replace(dest)
 elif changed:fail('generated levels differ: '+', '.join(changed)+'; compile with real validator first')
 print('PASS: 23 linked TakeOn levels; '+('updated '+str(len(changed)) if a.write else 'all compiled content equals embedded runtime documents'))
if __name__=='__main__':main()
