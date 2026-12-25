import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, it } from 'node:test'
import {
  assistantSessionId, chatTurn, continuationText, Drafts, extractReferences, fromLoopForge, LoopForgeClient, LoopForgeWorkspace,
  MachineService, pathTemplate, placeOf, redact, registrations, TraceStore, thoughtText, catalogOf, lockedEngine,
  CatalogService, ComposerService, CallLogService, looksLikeText, parseDelimited, previewKind, citesDshSessions, attachedFiles, conversationMessages, shadowCommands, LOOPFORGE_COMMAND_SHADOWS, CatalogCache, matches, mentionRows, parseQuery, referenceDetail, viewCrumbs, viewText,
  draftLabel, fallbackT, followLanguage, msg, traceparent,
} from '../dist/internal.js'
import { fakeLoopForge, reply, settingsFor, sse } from './fake-loopforge.mjs'

const clientFor = (url, traces = new TraceStore(), extra) => new LoopForgeClient(settingsFor(url, extra), traces)

describe('errors', () => {
  it('maps LoopForge answers onto stable codes', () => {
    assert.equal(fromLoopForge(401, 'unauthorized', '').code, 'auth.rejected')
    assert.equal(fromLoopForge(409, '生成期间不能改写会话', '').code, 'lf.conflict.generation_running')
    assert.equal(fromLoopForge(409, '会话已更新，请重新打开后发送', '').code, 'lf.conflict.session_changed')
    assert.equal(fromLoopForge(404, '', '').code, 'lf.not_found')
    assert.equal(fromLoopForge(503, '', '').code, 'lf.server')
  })

  it('reports missing configuration before calling LoopForge', async () => {
    const client = new LoopForgeClient(settingsFor('', { token: undefined }), new TraceStore())
    await assert.rejects(client.get('/api/projects'), error => error.code === 'config.missing_url')
  })

  it('names an unreachable LoopForge', async () => {
    await assert.rejects(clientFor('http://127.0.0.1:9').get('/api/projects'), error => error.code === 'net.unreachable')
  })
})

describe('traces', () => {
  it('never keeps tokens, cookies or query values', () => {
    assert.equal(redact('Authorization: Bearer afp_secret123 and afp_other'), 'Authorization: … and afp_…')
    assert.equal(pathTemplate('/api/assistant/sessions/afdsh0123456789abcdef0123/generation?stream=1&q=secret'), '/api/assistant/sessions/{id}/generation?stream={…}&q={…}')
    assert.equal(pathTemplate('/api/runs/run-1796893496585838056/logs'), '/api/runs/{id}/logs')
  })

  it('records every LoopForge call of an operation as a span', async () => {
    const lf = await fakeLoopForge({ 'GET /api/projects': () => [{ id: 'p' }], 'GET /api/runners': () => reply(500, { error: 'boom afp_leak' }) })
    try {
      const traces = new TraceStore()
      const client = clientFor(lf.url, traces)
      await traces.run('lf-abcdef12-000001', 'test', async () => {
        await client.get('/api/projects')
        await client.get('/api/runners', { mine: 1 }).catch(() => {})
      })
      const record = traces.get('lf-abcdef12-000001')
      assert.deepEqual(record.spans.map(span => [span.method, span.path, span.status]), [['GET', '/api/projects', 200], ['GET', '/api/runners?mine={…}', 500]])
      assert.equal(record.spans[1].note, 'boom afp_…')
      assert.equal(record.spans[0].origin, lf.url)
      assert.equal(lf.calls[0].headers['x-request-id'], 'lf-abcdef12-000001')
    } finally {
      await lf.close()
    }
  })
})

describe('routes', () => {
  it('answer failures with one error envelope carrying the trace id', async () => {
    const traces = new TraceStore()
    const [route] = registrations([{ method: 'GET', path: '/boom', op: 'boom', handle: async () => { throw fromLoopForge(401, '', '') } }], traces, async () => {})
    const response = await route.fetch(new Request('http://dsh/api/loopforge/v1/boom', { headers: { 'x-lf-trace': 'lf-abcdef12-00000a' } }))
    assert.equal(response.status, 401)
    const body = await response.json()
    assert.equal(body.error.code, 'auth.rejected')
    assert.equal(body.error.traceId, 'lf-abcdef12-00000a')
    assert.deepEqual(body.error.actions, ['open_settings', 'open_studio'])
    assert.equal(traces.get('lf-abcdef12-00000a').error.code, 'auth.rejected')
  })

  it('reject malformed trace ids and mint their own', async () => {
    const [route] = registrations([{ method: 'GET', path: '/ok', op: 'ok', handle: async () => ({ ok: true }) }], new TraceStore(), async () => {})
    const response = await route.fetch(new Request('http://dsh/api/loopforge/v1/ok', { headers: { 'x-lf-trace': '../../etc' } }))
    assert.match(response.headers.get('x-lf-trace'), /^lf-[0-9a-z]+-[0-9a-f]{6}$/u)
  })
})

describe('conversation turn', () => {
  const generation = (id, extra) => ({ id, sessionId: 's', status: 'running', events: null, ...extra })

  it('keeps activity from the summary frame and the increments, and ends on "completed"', async () => {
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}': () => undefined,
      'POST /api/assistant/generations': () => reply(202, { id: 'g1', status: 'running' }),
      'GET /api/assistant/sessions/{id}/generation': (_call, response) => sse(response, [
        generation('g1', { stream: { sequence: 1, answer: '', activity: [{ kind: 'status', text: '正在调用模型…' }] } }),
        generation('g1', { events: [{ sequence: 2, data: { kind: 'thinking', text: '想一想' } }] }),
        generation('g1', { events: [{ sequence: 3, data: { kind: 'tool', tool: 'runs_get', detail: 'run-1' } }] }),
        generation('g1', { status: 'completed', events: [], reply: { message: '好的', drafts: [{ tool: 'runs_start', body: {} }] } }),
      ]),
      'GET /api/assistant/sessions/{id}/native-approvals': () => [],
    })
    try {
      const steps = []
      for await (const step of chatTurn(clientFor(lf.url), new Drafts(() => clientFor(lf.url)), 'dsh-1', {
        message: 'hi', references: [], history: [], approvalMode: 'confirm',
        place: async () => ({ projectId: 'welcome', knowledgeRefs: [], execution: { pool: 'cloud' } }),
      })) steps.push(step)
      assert.deepEqual(steps.filter(step => step.activity).map(step => step.activity.kind), ['status', 'thinking', 'tool'])
      assert.deepEqual(steps.at(-1), { result: { message: '好的', awaiting: 1 } })
      const started = lf.calls.find(call => call.path === '/api/assistant/generations').body
      assert.equal(started.sessionId, assistantSessionId('dsh-1'))
      assert.deepEqual(started.executionTarget, { pool: 'cloud' })
      assert.equal(started.projectId, 'welcome')
    } finally {
      await lf.close()
    }
  })

  it('uploads attached files into the conversation\'s project and sends them with the message', async () => {
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}': () => undefined,
      'POST /api/assistant/attachments': call => ({ id: `att-${lf.calls.filter(c => c.path === '/api/assistant/attachments').length}`, name: /filename="([^"]+)"/u.exec(call.body)[1], mimeType: 'text/plain', size: 5 }),
      'POST /api/assistant/generations': () => reply(202, { id: 'g1', status: 'running' }),
      'GET /api/assistant/sessions/{id}/generation': (_call, response) => sse(response, [generation('g1', { status: 'completed', events: [], reply: { message: '收到', drafts: [] } })]),
      'GET /api/assistant/sessions/{id}/native-approvals': () => [],
    })
    try {
      const files = [{ name: 'a.txt', mimeType: 'text/plain', read: async () => new TextEncoder().encode('hello') }, { name: 'b.png', mimeType: 'image/png', read: async () => new Uint8Array([1, 2]) }]
      for await (const _ of chatTurn(clientFor(lf.url), new Drafts(() => clientFor(lf.url)), 'dsh-1', {
        message: '看附件', references: [], history: [], approvalMode: 'confirm', files,
        place: async () => ({ projectId: 'welcome', knowledgeRefs: [], execution: { pool: 'cloud' } }),
      })) { /* drain */ }
      const uploads = lf.calls.filter(call => call.path === '/api/assistant/attachments')
      assert.equal(uploads.length, 2)
      assert.match(uploads[0].body, /name="projectId"\r\n\r\nwelcome/u)
      assert.match(uploads[0].body, /hello/u)
      const sent = lf.calls.find(call => call.path === '/api/assistant/generations').body.messages.at(-1)
      assert.deepEqual(sent.attachments.map(item => [item.id, item.name]), [['att-1', 'a.txt'], ['att-2', 'b.png']])
    } finally {
      await lf.close()
    }
  })

  it('takes the files of the message being sent and stops on one LoopForge cannot take', async () => {
    const handle = (name, bytes, path) => `[File ${JSON.stringify(name)} (${bytes} bytes, sha256:766883b7): verbatim read-only copy saved at ${JSON.stringify(path)}. Read that path with your file tools when its contents are needed.]`
    const { mkdtemp, writeFile } = await import('node:fs/promises')
    const dir = await mkdtemp('/tmp/lf-attach-')
    await writeFile(`${dir}/note.md`, '# hi')
    await writeFile(`${dir}/shot.png`, 'png')
    const user = (content, kind = 'user') => ({ role: 'user', content, source: { kind } })
    const latest = user([
      { type: 'image', attachment: { attachmentId: 'img-1', mediaType: 'image/png', bytes: 3, width: 1, height: 1 } },
      { type: 'text', text: handle('note.md', 4, `${dir}/note.md`) },
      { type: 'text', text: '看看' },
    ])
    const earlier = user([{ type: 'text', text: handle('old.txt', 1, '/gone/old.txt') }])
    const files = attachedFiles([earlier, { role: 'assistant', content: 'ok' }, latest, user([{ type: 'text', text: '<runtime/>' }], 'runtime-context')], () => `${dir}/shot.png`)
    assert.deepEqual(files.map(file => [file.name, file.mimeType]), [['image-1.png', 'image/png'], ['note.md', 'text/markdown']])
    assert.equal(new TextDecoder().decode(await files[1].read()), '# hi')
    assert.deepEqual(conversationMessages([latest]).map(message => message.content), ['看看'])
    assert.throws(() => attachedFiles([latest], () => undefined), error => error.code === 'plugin.invalid_input' && /读不到附件/u.test(error.message))
    assert.throws(() => attachedFiles([user([{ type: 'text', text: handle('big.zip', 11 * 1024 * 1024, `${dir}/note.md`) }])], () => undefined), error => /10 MB/u.test(error.message))
  })

  it('recovers its own generation when a retried start meets a conflict', async () => {
    let started
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', messages: [] }),
      'POST /api/assistant/generations': call => { started = call.body; return reply(409, { error: '会话已更新，请重新打开后发送' }) },
      'GET /api/assistant/sessions/{id}/generation': (call, response) => (call.query.stream
        ? sse(response, [generation('g7', { status: 'completed', events: [], reply: { message: 'done', drafts: [] } })])
        : generation('g7', { clientRequestId: started.clientRequestId })),
    })
    try {
      const steps = []
      for await (const step of chatTurn(clientFor(lf.url), new Drafts(() => clientFor(lf.url)), 'dsh-2', {
        message: 'again', references: [], history: [], approvalMode: 'auto', place: async () => { throw new Error('not first message') },
      })) steps.push(step)
      assert.equal(steps.at(-1).result.message, 'done')
    } finally {
      await lf.close()
    }
  })

  it('turns activity into reasoning text', () => {
    assert.equal(thoughtText({ kind: 'status', text: '正在调用模型…' }, false), '· 正在调用模型…\n')
    assert.equal(thoughtText({ kind: 'answer', text: 'x' }, true), '')
  })
})

describe('confirming a draft', () => {
  const drafted = { message: '起草', drafts: [{ tool: 'runs_start', body: { workflowId: 'w' } }] }

  it('merges the receipt into a fresh read, so a message written meanwhile survives', async () => {
    let stored = { id: 's', title: 't', messages: [{ role: 'user', content: 'go' }, { role: 'assistant', content: JSON.stringify(drafted) }] }
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, { error: '生成不存在' }),
      'GET /api/assistant/sessions/{id}': () => stored,
      'POST /mcp': () => {
        // Another client writes while the tool runs.
        stored = { ...stored, messages: [...stored.messages, { role: 'user', content: 'meanwhile' }] }
        return { jsonrpc: '2.0', id: 1, result: { isError: false, content: [], structuredContent: { data: { id: 'run-9' } } } }
      },
      'PUT /api/assistant/sessions/{id}': call => { stored = call.body; return stored },
    })
    try {
      const outcome = await new Drafts(() => clientFor(lf.url)).apply('s', 1, 0, { tool: 'runs_start', body: { workflowId: 'w' } })
      assert.equal(outcome.receipt, 'saved')
      assert.equal(outcome.continuation, continuationText('runs_start'))
      assert.equal(stored.messages.at(-1).content, 'meanwhile')
      const draft = JSON.parse(stored.messages[1].content).drafts[0]
      assert.deepEqual([draft.saved, draft.savedResult], [true, { id: 'run-9' }])
      assert.equal(lf.calls.find(call => call.path === '/mcp').headers['x-agentflow-chat-session'], 's')
    } finally {
      await lf.close()
    }
  })

  it('refuses a draft that changed since the person saw it', async () => {
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', messages: [{ role: 'assistant', content: JSON.stringify(drafted) }] }),
    })
    try {
      await assert.rejects(new Drafts(() => clientFor(lf.url)).apply('s', 0, 0, { tool: 'runs_start', body: { workflowId: 'other' } }), error => error.code === 'lf.conflict.draft_changed')
      assert.equal(lf.calls.some(call => call.path === '/mcp'), false)
    } finally {
      await lf.close()
    }
  })

  it('keeps an unsaved receipt pending and blocks a second confirmation', async () => {
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', messages: [{ role: 'assistant', content: JSON.stringify(drafted) }] }),
      'POST /mcp': () => ({ result: { structuredContent: { data: { id: 'run-1' } } } }),
      'PUT /api/assistant/sessions/{id}': () => reply(503, { error: 'down' }),
    })
    try {
      const drafts = new Drafts(() => clientFor(lf.url), { retryMs: [] })
      const outcome = await drafts.apply('s', 0, 0, undefined)
      assert.equal(outcome.receipt, 'pending')
      // No continuation yet: it would ask the assistant to check a receipt that is not stored.
      assert.equal('continuation' in outcome, false)
      assert.equal(drafts.isPending('s', 0, 0), true)
      await assert.rejects(drafts.apply('s', 0, 0, undefined), error => error.code === 'lf.receipt_pending')
      assert.equal(lf.calls.filter(call => call.path === '/mcp').length, 1)
    } finally {
      await lf.close()
    }
  })

  const until = async (check, ms = 2000) => {
    const end = Date.now() + ms
    while (!check()) {
      if (Date.now() > end) throw new Error('timed out')
      await new Promise(resolve => setTimeout(resolve, 10))
    }
  }

  it('waits for a running turn, then stores the receipt and owes the continuation once', async () => {
    let stored = { id: 's', messages: [{ role: 'assistant', content: JSON.stringify(drafted) }] }
    let running = false
    let puts = 0
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => (running ? { status: 'running' } : reply(404, {})),
      'GET /api/assistant/sessions/{id}': () => stored,
      'POST /mcp': () => ({ result: { structuredContent: { data: { id: 'run-1' } } } }),
      'PUT /api/assistant/sessions/{id}': call => {
        puts += 1
        if (puts === 1) return reply(503, { error: 'down' })
        stored = call.body
        return stored
      },
    })
    try {
      const drafts = new Drafts(() => clientFor(lf.url), { retryMs: [20, 20], busyMs: 20 })
      assert.equal((await drafts.apply('s', 0, 0, undefined)).receipt, 'pending')
      running = true
      await new Promise(resolve => setTimeout(resolve, 80))
      assert.equal(puts, 1, 'no write while a turn is running')
      assert.equal(drafts.receiptState('s', 0, 0), 'syncing')
      running = false
      await until(() => !drafts.isPending('s', 0, 0))
      assert.equal(JSON.parse(stored.messages[0].content).drafts[0].saved, true)
      assert.deepEqual(drafts.owedContinuations('s').map(item => item.tool), ['runs_start'])
      assert.equal(drafts.claimContinuation('s', 0, 0).continuation, continuationText('runs_start'))
      assert.equal(drafts.claimContinuation('s', 0, 0), undefined)
    } finally {
      await lf.close()
    }
  })

  it('gives up visibly, then writes back on request', async () => {
    let failing = true
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', messages: [{ role: 'assistant', content: JSON.stringify(drafted) }] }),
      'POST /mcp': () => ({ result: { structuredContent: { data: { id: 'run-1' } } } }),
      'PUT /api/assistant/sessions/{id}': call => (failing ? reply(503, { error: 'down' }) : call.body),
    })
    try {
      const drafts = new Drafts(() => clientFor(lf.url), { retryMs: [10] })
      await drafts.apply('s', 0, 0, undefined)
      await until(() => drafts.receiptState('s', 0, 0) === 'failed')
      await assert.rejects(drafts.apply('s', 0, 0, undefined), error => error.code === 'lf.receipt_pending')
      await assert.rejects(drafts.retryReceipt('s', 0, 0), error => error.code === 'lf.server')
      assert.equal(drafts.receiptState('s', 0, 0), 'failed')
      failing = false
      assert.deepEqual(await drafts.retryReceipt('s', 0, 0), { receipt: 'saved' })
      assert.equal(drafts.isPending('s', 0, 0), false)
      assert.equal(drafts.owedContinuations('s').length, 1)
      assert.equal(lf.calls.filter(call => call.path === '/mcp').length, 1)
    } finally {
      await lf.close()
    }
  })

  it('remembers an unrecorded receipt across a restart', async () => {
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', messages: [{ role: 'assistant', content: JSON.stringify(drafted) }] }),
      'POST /mcp': () => ({ result: { structuredContent: { data: { id: 'run-1' } } } }),
      'PUT /api/assistant/sessions/{id}': () => reply(503, { error: 'down' }),
    })
    const dir = await mkdtemp(join(tmpdir(), 'lf-receipts-'))
    try {
      const file = join(dir, 'receipts.json')
      await new Drafts(() => clientFor(lf.url), { file, retryMs: [] }).apply('s', 0, 0, undefined)
      const restarted = new Drafts(() => clientFor(lf.url), { file, retryMs: [] })
      assert.equal(restarted.receiptState('s', 0, 0), 'failed')
      await assert.rejects(restarted.apply('s', 0, 0, undefined), error => error.code === 'lf.receipt_pending')
      assert.equal(lf.calls.filter(call => call.path === '/mcp').length, 1)
    } finally {
      await lf.close()
      await rm(dir, { recursive: true, force: true })
    }
  })

  it('uses confirm-definition on runner-backed enterprise sessions without calling /mcp or PUT', async () => {
    const proposalReply = { message: 'ok', drafts: [{ tool: 'runs_start', body: { workflowId: 'w' }, proposal: { timing: 'start' } }] }
    let stored = { id: 's', bodyLocation: 'runner', bodyVersion: 3, messages: [{ role: 'assistant', content: JSON.stringify(proposalReply) }] }
    let shouldContinue = true
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => stored,
      'POST /api/assistant/sessions/{id}/proposals': call => {
        assert.equal(call.body.bodyVersion, stored.bodyVersion)
        const accepted = { message: 'ok', drafts: [{ ...proposalReply.drafts[0], decision: call.body.decision }] }
        stored = { ...stored, bodyVersion: stored.bodyVersion + 1, messages: [{ role: 'assistant', content: JSON.stringify(accepted) }] }
        return { session: stored }
      },
      'POST /api/assistant/sessions/{id}/confirm-definition': call => {
        assert.deepEqual(call.body, { messageIndex: 0, draftIndex: 0, bodyVersion: 4 })
        return { session: stored, continue: shouldContinue }
      },
    })
    try {
      const drafts = new Drafts(() => clientFor(lf.url))
      const first = await drafts.apply('s', 0, 0, { tool: 'runs_start', body: { workflowId: 'w' } })
      assert.equal(first.receipt, 'saved')
      assert.equal(first.continuation, continuationText('runs_start'))
      shouldContinue = false
      const repeat = await drafts.apply('s', 0, 0, undefined)
      assert.deepEqual(repeat, { tool: 'runs_start', alreadyDone: true })
      await drafts.decideProposal('s', 0, 0, 'declined')
      assert.equal(lf.calls.filter(call => call.path === '/api/assistant/sessions/s/proposals').at(-1).body.bodyVersion, 4)
      assert.equal(lf.calls.some(call => call.path === '/mcp'), false)
      assert.equal(lf.calls.some(call => call.method === 'PUT'), false)
    } finally {
      await lf.close()
    }
  })

  it('uses sop-drafts/execute on DB-backed enterprise sessions and falls back to /mcp on 404', async () => {
    let sopStatus = 200
    let stored = {
      id: 's', historyRevision: 5,
      messages: [{ role: 'assistant', generationId: 'g1', createdAt: '2026-12-21T00:00:00Z', content: JSON.stringify(drafted) }],
    }
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}/generation': () => reply(404, {}),
      'GET /api/assistant/sessions/{id}': () => stored,
      'POST /api/assistant/sessions/{id}/sop-drafts/execute': call => {
        assert.deepEqual(call.body, { messageIndex: 0, draftIndex: 0, historyRevision: 5, generationId: 'g1', createdAt: '2026-12-21T00:00:00Z' })
        return sopStatus === 200 ? { id: 'run-sop' } : reply(404, { error: 'not found' })
      },
      'POST /mcp': () => ({ result: { structuredContent: { data: { id: 'run-mcp' } } } }),
      'PUT /api/assistant/sessions/{id}': call => { stored = call.body; return stored },
    })
    try {
      const first = await new Drafts(() => clientFor(lf.url)).apply('s', 0, 0, undefined)
      assert.equal(first.receipt, 'saved')
      assert.deepEqual(JSON.parse(stored.messages[0].content).drafts[0].savedResult, { id: 'run-sop' })
      assert.equal(lf.calls.some(call => call.path === '/mcp'), false)

      sopStatus = 404
      stored = { ...stored, messages: [{ role: 'assistant', generationId: 'g1', createdAt: '2026-12-21T00:00:00Z', content: JSON.stringify(drafted) }] }
      const fallback = await new Drafts(() => clientFor(lf.url)).apply('s', 0, 0, undefined)
      assert.equal(fallback.receipt, 'saved')
      assert.deepEqual(JSON.parse(stored.messages[0].content).drafts[0].savedResult, { id: 'run-mcp' })
    } finally {
      await lf.close()
    }
  })
})

describe('trace context', () => {
  it('sends one W3C trace per plugin trace, with a fresh span per request', () => {
    const [a, b] = [traceparent('lf-abcdef12-000001'), traceparent('lf-abcdef12-000001')]
    assert.match(a, /^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/u)
    assert.equal(a.split('-')[1], b.split('-')[1])
    assert.notEqual(a.split('-')[2], b.split('-')[2])
    assert.notEqual(traceparent('lf-abcdef12-000002').split('-')[1], a.split('-')[1])
  })
})

describe('execution machine', () => {
  const runners = [{ id: 'r1', name: 'My Mac', status: 'online', canUseInConversation: true }, { id: 'r2', name: 'Box', status: 'offline', canUseInConversation: true }]

  it('stops the first message when the configured machine cannot run it', async () => {
    const lf = await fakeLoopForge({ 'GET /api/runners': () => runners, 'GET /api/runners/default': () => ({ cloudPool: { configured: true, online: 1 } }) })
    try {
      const machines = new MachineService(() => clientFor(lf.url))
      assert.deepEqual(await machines.targetFor('', 'p'), { pool: 'cloud' })
      assert.deepEqual(await machines.targetFor('r1', 'p'), { pool: 'runner', runnerId: 'r1' })
      await assert.rejects(machines.targetFor('r2', 'p'), error => error.code === 'runner.unavailable' && /离线/u.test(error.message))
      await assert.rejects(machines.targetFor('gone', 'p'), error => error.code === 'runner.unavailable')
    } finally {
      await lf.close()
    }
  })

  it('sends a first message with the project picked just before it', async () => {
    const lf = await fakeLoopForge({
      'GET /api/projects': () => [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }],
      'GET /api/assistant/sessions/{id}': async () => {
        await new Promise(resolve => setTimeout(resolve, 150))
        return reply(404, { error: 'not found' })
      },
    })
    try {
      const client = () => clientFor(lf.url)
      const settings = settingsFor(lf.url, { projectId: 'a' })
      const composer = new ComposerService(client, () => settings, new CatalogService(client), new MachineService(client))
      const picked = composer.setProject('dsh-1', 'b')
      assert.equal(composer.draftPlace('dsh-1').projectId, 'a')
      await composer.settled('dsh-1')
      assert.equal(composer.draftPlace('dsh-1').projectId, 'b')
      assert.equal((await picked).projectId, 'b')
      await assert.rejects(composer.setProject('dsh-1', 'missing'), RangeError)
      await composer.settled('dsh-1')
      assert.equal(composer.draftPlace('dsh-1').projectId, 'b')
    } finally {
      await lf.close()
    }
  })

  it('shows the configured machine until LoopForge fixes the conversation’s own', () => {
    assert.deepEqual(placeOf(undefined, undefined, { projectId: 'p', runnerId: 'r1' }).execution, { pool: 'runner', runnerId: 'r1' })
    const started = placeOf({ id: 's', projectId: 'p', executionTarget: { pool: 'cloud' }, messages: [] }, undefined, { projectId: 'p', runnerId: 'r1' })
    assert.deepEqual([started.execution, started.executionSource, started.projectEditable], [{ pool: 'cloud' }, 'conversation', false])
  })
})

describe('@ menu catalog', () => {
  const ref = (type, id, name, extra = {}) => ({ type, id, name, ...extra })
  const loops = Array.from({ length: 7 }, (_, i) => ref('sop', `w${i}`, `平台验收 ${i}`))
  const items = [...loops, ref('agent', 'a1', '审查员'), ref('run', 'run-9', '平台验收 0 · run-9'), ref('skill', 's1', 'lint', { projectName: '体验项目' })]

  it('filters the way LoopForge does', () => {
    assert.equal(matches(ref('agent', 'reviewer-7', '审查员'), 'REVIEWER'), true)
    assert.equal(matches(ref('skill', 's1', 'lint', { projectName: '体验项目' }), '体验'), true)
    assert.equal(matches(ref('sop', 'x', '发布'), 'loop'), true)
    assert.equal(matches(ref('agent', 'x', '发布'), 'loop'), false)
  })

  it('reads a kind view from the query and writes it back', () => {
    assert.deepEqual(parseQuery('LOOP/平台 '), { kind: 'sop', text: '平台' })
    assert.deepEqual(parseQuery('loop/'), { kind: 'sop', text: '' })
    assert.deepEqual(parseQuery('知识库/手册'), { kind: 'knowledge', text: '手册' })
    assert.deepEqual(parseQuery('src/app'), { kind: '', text: 'src/app' })
    assert.equal(viewText('sop', '平台'), '@Loop/平台')
    assert.equal(viewText('', '平台'), '@平台')
  })

  it('shows five rows per kind with a way into the rest', () => {
    const rows = mentionRows({ query: '平台', items, knowledge: [], linked: new Set(), projectId: '' })
    assert.deepEqual(rows.map(row => row.type), ['reference', 'reference', 'reference', 'reference', 'reference', 'more', 'reference'])
    assert.deepEqual(rows[5], { type: 'more', section: 'Loop', kind: 'sop', count: 7, text: '平台' })
    assert.equal(rows[6].item.id, 'run-9')
    const view = mentionRows({ query: 'LOOP/平台', items, knowledge: [], linked: new Set(), projectId: '' })
    assert.equal(view.length, 7)
    assert.ok(view.every(row => row.type === 'reference' && row.item.type === 'sop'))
  })

  it('opens on the LoopForge chat\'s kinds, with knowledge bases in a project', () => {
    const personal = mentionRows({ query: '', items, knowledge: [], linked: new Set(), projectId: '' })
    assert.deepEqual(personal.map(row => row.label), ['角色', '技能', '需求', 'Loop', '运行', '仓库'])
    assert.equal(personal[0].hint, '派给角色去做')
    const project = mentionRows({ query: '', items, knowledge: [], linked: new Set(), projectId: 'p' })
    assert.equal(project.at(-1).kind, 'knowledge')
    assert.equal(referenceDetail(ref('agent', 'a1', '审查员')), '共享 · a1')
    assert.equal(referenceDetail(ref('run', 'run-1', 'x · run-1', { projectName: 'P' })), 'P')
  })

  it('lists knowledge bases and marks linked ones', () => {
    const rows = mentionRows({ query: '手', items: [ref('agent', 'a1', '审查员')], knowledge: [{ id: 'k1', name: '手册', kind: 'Git' }], linked: new Set(['k1']), projectId: 'p' })
    assert.deepEqual(rows.map(row => row.type), ['knowledge'])
    assert.equal(rows[0].linked, true)
  })

  it('speaks the page language and reads a kind named in either', () => {
    const t = fallbackT('en')
    const personal = mentionRows({ query: '', items, knowledge: [], linked: new Set(), projectId: '' }, t)
    assert.deepEqual(personal.map(row => row.label), ['Agent', 'Skill', 'Issue', 'Loop', 'Run', 'Repository'])
    assert.equal(referenceDetail(ref('agent', 'a1', 'x'), t), 'Shared · a1')
    assert.equal(viewText('agent', '', t), '@Agent/')
    assert.deepEqual(parseQuery('agent/x'), { kind: 'agent', text: 'x' })
    assert.deepEqual(parseQuery('角色/x'), { kind: 'agent', text: 'x' })
    assert.deepEqual(viewCrumbs('Agent/', 'LoopForge', t).map(crumb => crumb.label), ['LoopForge', 'Agent'])
  })

  it('heads a kind view with the way back', () => {
    assert.equal(viewCrumbs('平台', 'LoopForge'), undefined)
    const crumbs = viewCrumbs('LOOP/平台', 'LoopForge')
    assert.deepEqual(crumbs.map(crumb => [crumb.label, !!crumb.current]), [['LoopForge', false], ['Loop', true]])
    assert.deepEqual(JSON.parse(crumbs[0].value), { kind: 'view', view: '', text: '平台' })
  })

  it('loads a project catalog in one call and pages the personal scope', async () => {
    const lf = await fakeLoopForge({
      'GET /api/projects': () => [{ id: 'p', name: 'P' }],
      'GET /api/assistant/sessions/{id}': () => reply(404, { error: 'not found' }),
      'GET /api/assistant/references': call => call.query.projectId
        ? [ref('sop', 'w1', 'LOOP 1'), { type: 'unknown', id: 'x', name: 'x' }]
        : { items: [ref('agent', `a${call.query.offset}`, `角色 ${call.query.offset}`)], ...(Number(call.query.offset) < 60 ? { nextOffset: Number(call.query.offset) + 30 } : {}) },
    })
    try {
      const client = () => clientFor(lf.url)
      const composerFor = projectId => new ComposerService(client, () => settingsFor(lf.url, { projectId }), new CatalogService(client), new MachineService(client))
      const project = await composerFor('p').referenceCatalog('dsh-1')
      assert.deepEqual(project, { projectId: 'p', items: [ref('sop', 'w1', 'LOOP 1')], complete: true })
      assert.equal(lf.calls.filter(call => call.path === '/api/assistant/references')[0].query.q, undefined)
      const personal = await composerFor('').referenceCatalog('dsh-2')
      assert.deepEqual([personal.items.map(item => item.id), personal.complete], [['a0', 'a30', 'a60'], true])
      assert.equal((await composerFor('p').referenceCatalog('dsh-3', '')).projectId, '')
    } finally {
      await lf.close()
    }
  })

  it('answers from memory and refreshes stale catalogs in the background', async () => {
    let now = 0
    let loads = 0
    const cache = new CatalogCache({ freshMs: 10, staleMs: 100 }, () => now)
    const load = async () => `v${++loads}`
    assert.equal(cache.peek('p'), undefined)
    assert.equal(await cache.get('p', load), 'v1')
    now = 5
    assert.equal(await cache.get('p', load), 'v1')
    assert.equal(loads, 1)
    now = 50
    assert.equal(await cache.get('p', load), 'v1')
    await new Promise(resolve => setTimeout(resolve, 0))
    assert.equal(cache.peek('p'), 'v2')
    now = 500
    assert.equal(await cache.get('p', load), 'v3')
    await assert.rejects(cache.get('q', async () => { throw new Error('down') }))
    assert.equal(await cache.get('q', load), 'v4')
  })
})

describe('file preview', () => {
  it('picks a preview by name, then media type, leaving the rest to the bytes', () => {
    assert.equal(previewKind('lf-badge.png'), 'image')
    assert.equal(previewKind('reports/welcome.MD'), 'markdown')
    assert.equal(previewKind('Dockerfile'), 'text')
    assert.equal(previewKind('archive.zip'), 'binary')
    assert.equal(previewKind('snapshot', 'image/webp'), 'image')
    assert.equal(previewKind('report', 'application/pdf'), 'pdf')
    assert.equal(previewKind('noext', 'application/octet-stream'), undefined)
  })

  it('tells text from binary by its first bytes', () => {
    assert.equal(looksLikeText(new TextEncoder().encode('验收附件\nline 2\n')), true)
    assert.equal(looksLikeText(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d])), false)
  })

  it('splits CSV with quoted fields and line breaks', () => {
    assert.deepEqual(parseDelimited('a,b\r\n"x, y","say ""hi"""\n3,', ','), [['a', 'b'], ['x, y', 'say "hi"'], ['3', '']])
    assert.deepEqual(parseDelimited('k\tv\n1\t2', '\t'), [['k', 'v'], ['1', '2']])
  })
})

describe('call log', () => {
  it('lists the conversation\'s turns newest first and opens one with LoopForge\'s diagnostics and the Host\'s requests', async () => {
    const handle = '[File "a.txt" (5 bytes, sha256:12345678): verbatim read-only copy saved at "/x/a.txt". Read it.]'
    const lf = await fakeLoopForge({
      'GET /api/assistant/sessions/{id}': () => ({ id: 's', projectId: 'p', executionTarget: { pool: 'cloud' }, runtimeMode: 'platform', messages: [
        { role: 'user', content: `${handle} 看看` },
        { role: 'assistant', content: '好的', generationId: 'g1', model: 'm', startedAt: '2026-01-01T00:00:00Z', createdAt: '2026-01-01T00:00:05Z', usage: { inputTokens: 10, outputTokens: 2 } },
        { role: 'user', content: '再来' },
      ] }),
      'GET /api/assistant/sessions/{id}/generation': () => ({ id: 'g2', status: 'running', startedAt: '2026-01-01T00:01:00Z' }),
      'GET /api/assistant/sessions/{id}/generations/{gid}/diagnostics': call => ({ generationId: call.path.split('/').at(-2), status: 'completed', attempts: [{ id: 'g1/1', engine: 'codebuddy' }] }),
    })
    try {
      const traces = new TraceStore()
      await traces.run('lf-abcdef12-123456', 'llm.turn', async () => { traces.span({ method: 'POST', path: '/api/assistant/generations', status: 202, ms: 5 }) })
      traces.tag('lf-abcdef12-123456', 'g1')
      const calls = new CallLogService(() => clientFor(lf.url, traces), traces)
      const list = await calls.turns('dsh-1')
      assert.deepEqual(list.turns.map(turn => [turn.generationId, turn.status]), [['g2', 'running'], ['g1', 'completed']])
      assert.equal(list.turns[1].prompt, '［附件 a.txt］ 看看')
      assert.equal(list.turns[0].prompt, '再来')
      const detail = await calls.turn('dsh-1', 'g1')
      assert.equal(detail.diagnostics.attempts[0].engine, 'codebuddy')
      assert.deepEqual(detail.traces.map(trace => trace.spans.length), [1])
      await assert.rejects(calls.turn('dsh-1', 'other'), error => error.code === 'plugin.not_in_conversation')
    } finally {
      await lf.close()
    }
  })
})

describe('routing and references', () => {
  it('shadows DSH loop commands on LoopForge agents with what LoopForge offers instead', () => {
    const registered = []
    shadowCommands({ register: definition => { registered.push(definition); return () => {} } })
    assert.deepEqual(registered.map(definition => definition.name), ['goal', 'plan', 'compact', 'permission'])
    assert.ok(registered.every(definition => definition.handler().kind === 'error' && definition.input.attachments === true))
    assert.match(registered.find(definition => definition.name === 'permission').handler().text, /审批方式/u)
    assert.equal(LOOPFORGE_COMMAND_SHADOWS.length, 4)
  })

  it('notices a turn citing DSH sessions, which LoopForge cannot use', () => {
    const user = (text, kind = 'user') => ({ role: 'user', content: [{ type: 'text', text }], source: { kind } })
    const snapshot = user('## Referenced sessions\n<referenced-sessions>\n[]\n</referenced-sessions>', 'context')
    assert.equal(citesDshSessions([user('看看 @旧会话'), snapshot]), true)
    assert.equal(citesDshSessions([user('看看 @旧会话'), snapshot, { role: 'assistant', content: 'x' }, user('继续')]), false)
    assert.equal(citesDshSessions([user('@平台验收 · 脚本与审批 请看')]), false)
  })

  it('answers sessions in the LoopForge folder only', () => {
    const workspace = new LoopForgeWorkspace('/home/me/.dsh/loopforge/workspace')
    workspace.attach({ id: 'w', path: '/home/me/.dsh/loopforge/workspace', sessionIds: ['moved-in'] })
    assert.equal(workspace.owns({ id: 'a', header: { cwd: '/home/me/.dsh/loopforge/workspace/' } }), true)
    assert.equal(workspace.owns({ id: 'moved-in', header: { cwd: '/elsewhere' } }), true)
    assert.equal(workspace.owns({ id: 'b', header: { cwd: '/home/me/project' } }), false)
  })

  it('splits draft tokens into text and LoopForge references', () => {
    const { content, references } = extractReferences('看 @[平台验收](loopforge:sop/welcome/welcome-workflow) 和 @[x](loopforge:file/p/1)')
    assert.equal(content, '看 @平台验收 和 @x')
    assert.deepEqual(references, [{ type: 'sop', id: 'welcome-workflow', name: '平台验收', projectId: 'welcome' }])
  })

  it('locks the CLI to the one that wrote the latest reply', () => {
    const catalog = catalogOf({ engines: [{ id: 'codebuddy', configured: true }, { id: 'kimi', configured: true }], models: [{ id: 'kimi:k3', engine: 'kimi' }, { id: 'claude-sonnet-5' }] })
    assert.equal(lockedEngine({ messages: [{ role: 'assistant', content: '{}', model: 'kimi:k3' }] }, catalog), 'kimi')
    assert.equal(lockedEngine({ messages: [] }, catalog), '')
    assert.equal(catalog.preferred.model, 'claude-sonnet-5')
  })
})

describe('host language', () => {
  it('follows the language the page sends', () => {
    try {
      followLanguage('en-US')
      assert.equal(msg('error.missingParam', { name: 'session' }), 'Missing parameter session.')
      assert.equal(draftLabel('issues_save'), 'Save issue')
      assert.match(LOOPFORGE_COMMAND_SHADOWS[0].text(), /goal/u)
      followLanguage('zh-CN')
      assert.equal(draftLabel('issues_save'), '保存需求')
      followLanguage(null)
      assert.equal(draftLabel('runs_start'), '启动运行')
    } finally {
      followLanguage('zh')
    }
  })
})
