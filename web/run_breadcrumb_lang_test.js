const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

// Run details label a run that has no requirement as "独立运行". The label must
// go through lfT like the rest of the run header, or English mode shows Chinese.
const source = fs.readFileSync(path.join(__dirname, 'app/runs.js'), 'utf8');
const line = source.split('\n').find(l => l.includes('const issueRef='));

assert.ok(line, 'renderRunDetail keeps its issueRef label');
assert.match(line, /lfT\('独立运行','Standalone run'\)/, 'standalone runs are labelled through lfT');

const lfT = (zh, en) => en;
assert.equal(eval(line.match(/:(lfT\(.*\));?$/)[1]), 'Standalone run');
console.log('ok');
