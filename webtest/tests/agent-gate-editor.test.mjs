import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Issue #1893: a Shell gate editor must preserve the script's interior
// whitespace and blank lines. Store the whole edited script as one element of
// the existing `commands` array instead of trimming every line.
const HEREDOC_SCRIPT = [
  "actual=$(cat <<'EOF'",
  '  keep leading spaces',
  'EOF',
  ')',
  '[ "$actual" = "  keep leading spaces" ]',
].join('\n');

const BLANK_LINE_SCRIPT = [
  "cat <<'EOF'",
  'first line',
  '',
  'third line',
  'EOF',
].join('\n');

// Arrays and objects built inside the jsdom vm realm have a different
// prototype, so read them back as JSON before comparing.
const readJSON = (app, expression) => JSON.parse(app.evaluate(`JSON.stringify(${expression})`));

function mountDraftGate(app, commands) {
  const draft = {
    id: 'gate-draft',
    prompt: '',
    artifactOutputs: [],
    interventions: [],
    hooks: [],
    loop: { enabled: false, maxIterations: 3, onExhausted: 'fail' },
    verification: [{
      id: 'gate-1',
      name: 'Heredoc gate',
      mode: 'command',
      stage: 'after_execution',
      required: true,
      onFailure: 'loop',
      executionScope: 'run',
      commands,
    }],
  };
  app.evaluate(`
    state.agentDraft=${JSON.stringify(draft)};
    document.body.insertAdjacentHTML('beforeend',
      '<div id="agentGovPanel"><div id="agentArtifactPanel"></div><div id="agentGatePanel"></div></div>');
    renderAgentGateEditors(state.agentDraft);
  `);
}

const openGateEditor = (app) => app.document.querySelector('button[data-editor-agent-gate="0"]').click();
const saveGateEditor = async (app) => {
  app.document.querySelector('#codeEditorSave').click();
  await settle(3);
};

test('gate editor save round-trips heredoc whitespace and blank-line-free content', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  mountDraftGate(app, [HEREDOC_SCRIPT]);

  openGateEditor(app);
  const editor = app.document.querySelector('#codeEditorTextarea');
  assert.equal(editor.value, HEREDOC_SCRIPT, 'editor opens with the unmodified script');

  await saveGateEditor(app);
  assert.deepEqual(
    readJSON(app, 'state.agentDraft.verification[0].commands'),
    [HEREDOC_SCRIPT],
    'save stores the complete script as one command',
  );

  openGateEditor(app);
  assert.equal(
    app.document.querySelector('#codeEditorTextarea').value,
    HEREDOC_SCRIPT,
    'reopening the editor shows the exact script',
  );
});

test('gate editor keeps intentional blank lines inside a heredoc body', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  mountDraftGate(app, [BLANK_LINE_SCRIPT]);

  openGateEditor(app);
  await saveGateEditor(app);

  const commands = readJSON(app, 'state.agentDraft.verification[0].commands');
  assert.deepEqual(commands, [BLANK_LINE_SCRIPT]);
  assert.ok(commands[0].includes('\n\n'), 'blank lines survive the save');
});

test('role save serialization keeps a multiline gate command intact', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  const saved = readJSON(app, `agentGatesForSave([{
    id:'gate-1',
    name:'Heredoc gate',
    mode:'command',
    required:true,
    onFailure:'loop',
    executionScope:'run',
    commands:[${JSON.stringify(HEREDOC_SCRIPT)}],
  }])`);
  assert.equal(saved.length, 1);
  assert.deepEqual(saved[0].commands, [HEREDOC_SCRIPT]);
  assert.equal(saved[0].executionScope, 'run');
});

test('existing multi-command gates still combine into one editable script', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  mountDraftGate(app, ['echo one', 'echo two']);

  openGateEditor(app);
  const editor = app.document.querySelector('#codeEditorTextarea');
  assert.equal(editor.value, 'echo one\necho two');
  await saveGateEditor(app);

  assert.deepEqual(
    readJSON(app, 'state.agentDraft.verification[0].commands'),
    ['echo one\necho two'],
  );
});

test('an empty editor clears the gate commands', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  mountDraftGate(app, [HEREDOC_SCRIPT]);

  openGateEditor(app);
  const editor = app.document.querySelector('#codeEditorTextarea');
  editor.value = '  \n\n  ';
  await saveGateEditor(app);

  assert.deepEqual(readJSON(app, 'state.agentDraft.verification[0].commands'), []);
});
