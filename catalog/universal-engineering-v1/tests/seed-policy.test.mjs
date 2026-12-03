import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=rel=>JSON.parse(fs.readFileSync(path.join(root,rel),'utf8'));
const repo=path.resolve(root,'../..');

test('default SQL seed excludes every unapproved Universal Engineering resource',()=>{
 const matrix=load('reviews/resource-matrix.json');
 const manifest=load('manifest.json');
 assert.equal(manifest.certified,false,'a certified release needs a separate reviewed seed contract');
 const pending=matrix.resources.filter(r=>r.status!=='certified');
 assert.equal(pending.filter(r=>['role','sop','pipeline'].includes(r.kind)).length,64);
 const migrations=path.join(repo,'migrations');
 const seeds=fs.readdirSync(migrations,{recursive:true,withFileTypes:true})
  .filter(e=>e.isFile()&&e.name.endsWith('.sql'));
 assert.ok(seeds.some(e=>e.parentPath===path.join(migrations,'seed')),'no production SQL seeds found');
 // Apply the policy to every migration as well as the seed directory: a
 // migration must not bypass the gate by inserting a pending asset or reference.
 for(const entry of seeds){
  const file=path.relative(migrations,path.join(entry.parentPath,entry.name));
  const sql=fs.readFileSync(path.join(migrations,file),'utf8');
  for(const resource of pending){
   if(resource.kind==='marketplace-target')continue;
   assert.ok(!sql.includes(resource.resourceId),
    file+' contains uncertified Universal Engineering ID '+resource.resourceId);
  }
 }
});
