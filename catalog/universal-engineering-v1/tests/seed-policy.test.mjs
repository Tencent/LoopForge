import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=rel=>JSON.parse(fs.readFileSync(path.join(root,rel),'utf8'));
const repo=path.resolve(root,'../..');

test('default SQL seed includes all 108 Universal Engineering resources',()=>{
 const matrix=load('reviews/resource-matrix.json');
 const seedFile=path.join(repo,'migrations','seed','003_universal_engineering_v1.sql');
 assert.ok(fs.existsSync(seedFile),'missing migrations/seed/003_universal_engineering_v1.sql');
 const sql=fs.readFileSync(seedFile,'utf8');
 const catalogResources=matrix.resources.filter(r=>r.kind!=='marketplace-target');
 assert.equal(catalogResources.length,108);
 for(const resource of catalogResources){
  assert.ok(sql.includes(`'${resource.resourceId}'`),
   '003_universal_engineering_v1.sql missing Universal Engineering ID '+resource.resourceId);
 }
});
