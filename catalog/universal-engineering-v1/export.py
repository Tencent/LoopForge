"""Export the complete draft SDLC bundle offline; never install or publish."""
import argparse
import hashlib
import json
import re
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent
ID = re.compile(r'^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$')

def read(path):
    if path.is_symlink() or any(p.is_symlink() for p in path.parents if p != ROOT.parent):
        raise ValueError(f'symlink refused: {path.name}')
    return path.read_bytes()

def export_bundle(output, project_id=None, sandbox_id=None):
    if any(value is not None and not ID.fullmatch(value) for value in (project_id, sandbox_id)):
        raise ValueError('invalid project or sandbox ID')
    if sandbox_id is not None and project_id is None:
        raise ValueError('sandbox selection requires a staging project ID')
    cap = ROOT / 'capability'
    manifest = json.loads(read(cap / 'manifest.json'))
    role_bytes = read(ROOT / 'role-pack.json')
    plan_bytes = read(ROOT / 'integration-plan.json')
    steps = [{'kind':'capabilities','file':'capability-pack.zip','ids':[a['id'] for a in manifest['rules']+manifest['skills']]},
             {'kind':'roles','file':'role-pack.json','ids':[a['id'] for a in json.loads(role_bytes)['roles']]}]
    files = {'role-pack.json':role_bytes,'integration-plan.json':plan_bytes}
    known = set()
    for kind in ('sops','pipelines'):
        ids = []
        for f in sorted((ROOT/kind).glob('*.json')):
            w = json.loads(read(f))
            if w['id'] != f.stem or not ID.fullmatch(w['id']) or w['id'] in known or w['status'] != 'draft' or w['revision'] != 0 or w.get('shared') or w.get('generic'):
                raise ValueError(f'unsafe draft workflow: {f.name}')
            if any(n['type']=='sop' and n['sopWorkflowId'] not in known for n in w['nodes']):
                raise ValueError(f'unresolved child: {f.name}')
            if project_id is not None:
                w['projectId'] = project_id
            if sandbox_id is not None:
                w['sandboxProfileId'] = sandbox_id
            files[f'workflows/{kind}/{f.name}'] = (json.dumps(w,ensure_ascii=False,indent=2)+'\n').encode()
            ids.append(w['id']);known.add(w['id'])
        steps.append({'kind':kind,'directory':f'workflows/{kind}','ids':ids})
    output.mkdir(parents=True, exist_ok=False)
    with ZipFile(output/'capability-pack.zip', 'x', compression=ZIP_DEFLATED) as z:
        paths = [cap / 'manifest.json']
        for s in manifest['skills']:
            sdir = cap / 'skills' / s['id']
            paths.extend(f for f in sdir.rglob('*') if f.is_file())
        for f in sorted(paths):
            info=ZipInfo(f.relative_to(cap).as_posix(),date_time=(1980,1,1,0,0,0));info.compress_type=ZIP_DEFLATED;info.external_attr=0o100644<<16
            z.writestr(info,read(f))
    for rel, body in files.items():
        target=output/rel;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(body)
    digests={rel:hashlib.sha256((output/rel).read_bytes()).hexdigest() for rel in sorted([*files,'capability-pack.zip'])}
    plan={'format':'loopforge-sdlc-install-plan','schemaVersion':1,'status':'draft','certified':False,'projectId':project_id,'sandboxProfileId':sandbox_id,'steps':steps,'sha256':digests,'policy':'Manual private staging only; review IDs before writes; no overwrite, external packages, MCP bindings, publishing, run or production seed. Not transactional.'}
    (output/'install-plan.json').write_text(json.dumps(plan,ensure_ascii=False,indent=2)+'\n')

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('output',type=Path)
    p.add_argument('--project-id')
    p.add_argument('--sandbox-id')
    args=p.parse_args()
    export_bundle(args.output,args.project_id,args.sandbox_id)
    print('Draft SDLC bundle exported; staging review required.')

if __name__=='__main__':
    main()
