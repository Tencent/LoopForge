const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const handlers = {};
let resize, nextFrame = 0;
const frames = new Map();
const flush = () => {
  for (const [id, callback] of frames) {
    frames.delete(id);
    callback();
  }
};
const stage = {classList: {toggle() {}}, style: {}};
const canvas = {
  clientWidth: 1200, clientHeight: 600, style: {},
  addEventListener(name, fn) { handlers[name] = fn; },
  getBoundingClientRect() { return {left: 0, top: 0}; }
};
const workflow = {id: 'flow', nodes: [
  {id: 'one', position: {x: 0, y: 0}},
  {id: 'two', position: {x: 500, y: 0}}
]};
const ctx = {
  state: {workflow},
  document: {getElementById: id => ({canvas, canvasStage: stage})[id]},
  ResizeObserver: class {constructor(fn) { resize = fn; } observe() {}},
  requestAnimationFrame(fn) { frames.set(++nextFrame, fn); return nextFrame; },
  cancelAnimationFrame(id) { frames.delete(id); },
  flowNodeMetrics: () => ({w: 200, h: 120}),
  clearTimeout() {}, setTimeout() {}
};
const viewport = vm.runInNewContext(fs.readFileSync('app/flow-viewport.js', 'utf8') + '\nflowViewport', ctx);
const pose = () => [viewport.x, viewport.y, viewport.zoom];
function changeWidth(width) {
  canvas.clientWidth = width;
  resize();
  flush();
}
viewport.bind();
viewport.afterRender();
flush();
assert.deepEqual(pose(), [250, 240, 1]);
changeWidth(640);
assert.equal(viewport.zoom, 0.8);
changeWidth(1200);
assert.deepEqual(pose(), [250, 240, 1]);

// A delayed drawer adjustment must not override a newer user gesture.
viewport.fitAfterDrawerChange();
viewport.zoomBy(1.25);
const zoomed = pose();
changeWidth(640);
assert.deepEqual(pose(), zoomed);
viewport.fit();
assert.equal(viewport.zoom, 0.8);
viewport.saveBeforeAIDrawer();
handlers.wheel({deltaX: 12, deltaY: 14, preventDefault() {}});
const panned = pose();
viewport.restoreAfterAIDrawer();
changeWidth(1200);
assert.deepEqual(pose(), panned);
workflow.id = 'next';
viewport.afterRender();
flush();
assert.deepEqual(pose(), [250, 240, 1], 'changing workflow restores automatic framing');
