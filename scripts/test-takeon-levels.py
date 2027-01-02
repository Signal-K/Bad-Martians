"""Adapter parity and fail-closed tests. No native gameplay fixture seeding."""
import copy,importlib.util,json,unittest,tempfile,shutil
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
spec=importlib.util.spec_from_file_location('compiler',ROOT/'scripts/compile-takeon-levels.py')
c=importlib.util.module_from_spec(spec);spec.loader.exec_module(c)
class AdapterTests(unittest.TestCase):
 def setUp(self):
  self.identity=c.read(ROOT/'takeon/level-identity.json');self.registry=c.read(ROOT/'takeon/registry.json');self.d=c.read(ROOT/'content/levels/hm-01.json')
 def compile(self,d):return c.compile_level(d,self.identity,self.registry)
 def test_all(self):
  out=c.compile_all(ROOT);self.assertEqual(len(out),23)
  for n,d in out.items():self.assertEqual(d,c.read(ROOT/'game/data/levels'/n))
 def test_unknown_action(self):
  d=copy.deepcopy(self.d);d['actions'][1]['operation']='award-credits';self.assertRaises(c.CompileError,self.compile,d)
 def test_scene_bound(self):
  d=copy.deepcopy(self.d);d['sceneId']='moon-rover-course';self.assertRaises(c.CompileError,self.compile,d)
 def test_extra_fields(self):
  d=copy.deepcopy(self.d);d['actions'][0]['parameters']['freeParts']=True;self.assertRaises(c.CompileError,self.compile,d)
 def test_unsupported_gravity(self):
  d=copy.deepcopy(self.d);d['actions'][0]['parameters']['gravity']=1;d['actions'][0]['parameters']['hasGravity']=True;self.assertRaises(c.CompileError,self.compile,d)
 def test_duplicate_mix(self):
  d=copy.deepcopy(self.d);d['actions'].insert(2,copy.deepcopy(d['actions'][1]));self.assertRaises(c.CompileError,self.compile,d)
 def test_limit(self):
  d=copy.deepcopy(self.d);d['actions'][0]['parameters']['length']=999;self.assertRaises(c.CompileError,self.compile,d)
 def test_real_level_edit_reaches_output(self):
  d=copy.deepcopy(self.d);d['actions'][0]['parameters']['length']=72;out=self.compile(d);self.assertEqual(out['world']['length'],72);self.assertEqual(out['id'],1);self.assertEqual(out['rules']['parts_kit'],self.identity['hm-01']['metadata']['rules']['parts_kit'])
 def test_actual_ssjson_authoritative_and_legacy_serialization(self):
  baseline=c.compile_all(ROOT)
  with tempfile.TemporaryDirectory() as td:
   root=Path(td)
   shutil.copytree(ROOT/'content',root/'content');shutil.copytree(ROOT/'takeon',root/'takeon')
   (root/'scripts').mkdir();shutil.copytree(ROOT/'scripts/vendor',root/'scripts/vendor')
   shutil.copy2(ROOT/'scripts/read-ssjson-levels.mjs',root/'scripts/read-ssjson-levels.mjs')
   self.assertEqual({n:c.encode(d) for n,d in c.compile_all(root).items()},{n:c.encode(d) for n,d in baseline.items()})
   f=root/'content/levels/hm-01.ssjson';old=f.read_text();changed=old.replace('"length": 80','"length": 72',1);self.assertNotEqual(old,changed);f.write_text(changed)
   self.assertRaisesRegex(c.CompileError,'mirror drift',c.compile_all,root)
   updates={};out=c.compile_all(root,allow_mirror_update=True,mirror_updates=updates)
   self.assertEqual(out['01.json']['world']['length'],72);self.assertEqual(updates['hm-01']['actions'][0]['parameters']['length'],72)
   self.assertEqual(c.read(root/'content/levels/hm-01.json')['actions'][0]['parameters']['length'],80)
   f.write_text(changed.replace('"length": 72','"length": true',1))
   self.assertRaises(c.CompileError,c.compile_all,root,allow_mirror_update=True,mirror_updates={})
   for src in (root/'content/levels').glob('*.ssjson'):src.unlink()
   self.assertEqual({n:c.encode(d) for n,d in c.compile_all(root).items()},{n:c.encode(d) for n,d in baseline.items()})
if __name__=='__main__':unittest.main()
