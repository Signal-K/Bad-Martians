#!/usr/bin/env python3
"""Use the central TakeOn pinned framework for local HM testing."""
import argparse, hashlib, os, pathlib, subprocess, sys
ROOT=pathlib.Path(__file__).resolve().parents[1]
REV='8a5b6fc83606c91e80c7ec087c0421fc32fb9bee'
URL='https://github.com/Signal-K/takeon.git'
FILES={'pb_sync.py':'a253df78a20793b2a75db2437febb0f8f57a1712c198d51a9147407c67560de8','framework.lock.json':'79f2a403ca21d397f85b261b917996d239c3b28361ea74f167f57a201cad2332'}
def run(*args,**kw): subprocess.run(args,check=True,**kw)
def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('action',choices=['pull','verify','compose','build-game'])
    p.add_argument('--takeon-checkout',type=pathlib.Path)
    p.add_argument('--hub-checkout',type=pathlib.Path)
    p.add_argument('--spoke-only',action='store_true',help='Migration-only rehearsal, not full HM backend')
    a=p.parse_args()
    local=ROOT/'.local-pb-tool'; bundle=ROOT/'.local-pb'
    local.mkdir(exist_ok=True)
    repo=a.takeon_checkout
    if repo is None:
        repo=local/'repo'
        if not repo.exists(): run('git','clone','--filter=blob:none','--no-checkout',URL,str(repo))
        run('git','-C',str(repo),'fetch','--depth','1','origin',REV)
    for name,digest in FILES.items():
        data=subprocess.check_output(['git','-C',str(repo),'show',REV+':tools/pb-sync/'+name])
        if hashlib.sha256(data).hexdigest()!=digest: raise SystemExit('Central tool checksum drift: '+name)
        (local/name).write_bytes(data)
    cli=[sys.executable,str(local/'pb_sync.py')]
    if a.action=='pull':
        args=['pull',str(bundle),'--takeon-checkout',str(repo)]
        if a.spoke_only: args+=['--services','takeon']
        if a.hub_checkout: args+=['--hub-checkout',str(a.hub_checkout)]
        run(*cli,*args)
    elif a.action=='verify':
        for name in (['takeon'] if a.spoke_only else ['hub','takeon']): run(*cli,'verify',str(bundle),name)
    else:
        if a.spoke_only: raise SystemExit('Full hub required for HM shared-backend testing')
        for name in ('hub','takeon'): run(*cli,'verify',str(bundle),name)
        if a.action=='compose': run(*cli,'compose',str(bundle))
        else:
            env=dict(os.environ,HM_API_URL='http://127.0.0.1:8090',HM_CLERK_KEY='',HM_POSTHOG_KEY='off',HM_BUILD_ID='local-pb-'+REV[:12])
            run('bash',str(ROOT/'scripts/build-dist.sh'),cwd=ROOT,env=env)
if __name__=='__main__': main()
