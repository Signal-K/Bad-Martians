"""Compile only known, repository-owned source descriptors into preview embed."""
import json,sys,pathlib
root=pathlib.Path(__file__).resolve().parent.parent
read=lambda p:json.loads((root/p).read_text())
project=read('project.takeon.json');world=read('world/system.json')
levels=[json.loads(p.read_text()) for p in sorted((root/'content/levels').glob('*.json'))]
scenes=[json.loads(p.read_text()) for p in sorted((root/'content/scenes').glob('*.json'))]
manifest={'schemaVersion':1,'gameId':project['gameId'],'moduleRevision':project['module']['revision'],'registryVersion':project['registryVersion'],'system':world['system'],'sites':world['sites'],'scenes':scenes,'levels':levels}
bundle={'baseRevision':'4be155292dca73869ee25bbe90287ebdb1421f27','manifest':manifest,'registry':read('takeon/registry.json'),'identity':read('takeon/level-identity.json')}
(root/'preview/bundle.json').write_text(json.dumps(bundle,separators=(',',':'),ensure_ascii=False)+'\n')
