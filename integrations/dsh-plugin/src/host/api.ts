import type { Settings } from './config.js'
import { PluginError } from './errors.js'
import { indexField, logoResponse, required, textField, type Route } from './http/routes.js'
import { LoopForgeClient } from './loopforge/client.js'
import type { ComposerService } from './services/composer.js'
import type { ConversationService } from './services/conversation.js'
import type { Drafts, Operation } from './services/drafts.js'
import type { CallLogService } from './services/calls.js'
import type { MachineService } from './services/machines.js'
import { assistantSessionId } from './sessions.js'
import type { TraceStore } from './trace.js'
import { msg } from './i18n.js'

declare const __PLUGIN_VERSION__: string

export interface ApiDeps {
  settings: () => Settings
  client: () => LoopForgeClient
  traces: TraceStore
  composer: ComposerService
  conversation: ConversationService
  drafts: Drafts
  machines: MachineService
  calls: CallLogService
  workspace: () => { id?: string; path: string }
  hostVersion: () => string
}

/** An explicit scope for the `@` catalog: `scope=personal`, or `project=<id>`; absent means the conversation's own. */
const scopeOf = (params: URLSearchParams) => (params.get('scope') === 'personal' ? '' : params.get('project') ?? undefined)

/**
 * A LoopForge file served from DSH's origin. Its content is not ours: unless
 * it is a PDF (the browser's viewer needs a normal document) it is sandboxed,
 * so an HTML or SVG file opened on its own cannot run script as DSH.
 */
function fileResponse(upstream: Response) {
  const type = upstream.headers.get('content-type') ?? 'application/octet-stream'
  return new Response(upstream.body, {
    headers: {
      'content-type': type,
      'cache-control': 'no-store',
      'x-content-type-options': 'nosniff',
      ...(/^application\/pdf/iu.test(type) ? {} : { 'content-security-policy': "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; media-src 'self'" }),
    },
  })
}

/** What the browser may ask of the Host. Every operation is a Host method; the UI only calls it. */
export function apiRoutes(deps: ApiDeps): Route[] {
  const { settings, composer, conversation, drafts, machines, traces } = deps
  const configured = () => !!(settings().baseUrl && settings().token)

  const status = async (signal: AbortSignal) => {
    const current = settings()
    const base = {
      version: __PLUGIN_VERSION__,
      dsh: deps.hostVersion(),
      baseUrl: current.baseUrl,
      studioUrl: current.studioUrl,
      tokenRef: current.tokenRef,
      hasToken: !!current.token,
      workspace: deps.workspace(),
      capabilities: { executeDraft: false, sessionVersioning: false },
    }
    if (!current.baseUrl || !current.token) return { ...base, configured: false, ok: false }
    try {
      const reply = await deps.client().get<unknown[] | { projects?: unknown[] }>('/api/projects', undefined, signal)
      const projects = Array.isArray(reply) ? reply : reply?.projects ?? []
      return { ...base, configured: true, ok: true, projects: projects.length }
    } catch (error) {
      if (signal.aborted) throw error
      const failure = error instanceof PluginError ? error : new PluginError('unknown', String(error))
      traces.fail(traces.current()?.traceId ?? '', failure.code, failure.message)
      return { ...base, configured: true, ok: false, error: { code: failure.code, message: failure.message, traceId: traces.current()?.traceId } }
    }
  }

  return [
    // —— connection and settings ——
    { method: 'GET', path: '/status', op: 'settings.status', handle: ({ signal }) => status(signal) },
    {
      method: 'GET', path: '/settings/machines', op: 'settings.machines',
      handle: async ({ signal }) => {
        const choices = await machines.mine(signal)
        const runnerId = settings().runnerId
        const selected = choices.machines.find(machine => machine.id === runnerId)
        return { ...choices, selected: { runnerId, found: !runnerId || !!selected, online: !runnerId || !!selected?.online } }
      },
    },
    { method: 'GET', path: '/settings/projects', op: 'settings.projects', handle: async ({ signal }) => ({ projects: await composer.projects(signal) }) },
    { method: 'GET', path: '/logo', op: 'logo', handle: async ({ params }) => logoResponse(required(params, 'name')) },

    // —— diagnostics ——
    {
      method: 'GET', path: '/diagnostics/traces', op: 'diagnostics.list',
      handle: async ({ params }) => ({
        traces: traces.recent(Math.min(Number(params.get('limit')) || 20, 100), params.get('errorsOnly') === '1')
          .filter(record => !record.op.startsWith('diagnostics.'))
          .map(({ traceId, at, op, error, ms }) => ({ traceId, at, op, ms, ...(error ? { error } : {}) })),
      }),
    },
    {
      method: 'GET', path: '/diagnostics/trace', op: 'diagnostics.trace',
      handle: async ({ params }) => {
        const record = traces.get(required(params, 'id'))
        if (!record) throw new PluginError('lf.not_found', msg('error.traceGone'))
        return record
      },
    },
    {
      method: 'GET', path: '/diagnostics/report', op: 'diagnostics.report',
      handle: async () => {
        const current = settings()
        return {
          plugin: __PLUGIN_VERSION__,
          dsh: deps.hostVersion(),
          node: process.version,
          settings: {
            baseUrl: current.baseUrl, studioUrl: current.studioUrl, tokenRef: current.tokenRef,
            token: current.token ? msg('diag.configured') : msg('diag.unconfigured'),
            runnerId: current.runnerId || msg('diag.cloud'), projectId: current.projectId || msg('diag.unset'), approvalMode: current.approvalMode || msg('diag.lfDefault'),
          },
          workspace: deps.workspace(),
          errors: traces.recent(20, true).filter(record => !record.op.startsWith('diagnostics.')),
        }
      },
    },

    // —— composer ——
    {
      method: 'GET', path: '/composer', op: 'composer.read',
      handle: async ({ params }) => {
        if (!configured()) return { configured: false }
        const { value, stale } = await composer.states.read(required(params, 'session'))
        return { configured: true, stale, studioUrl: settings().studioUrl, ...(value as object) }
      },
    },
    {
      method: 'POST', path: '/composer/approval', op: 'composer.approval',
      handle: async ({ body, session }) => ({ approvalMode: composer.setApprovalMode(await session(), textField((await body()).mode)) }),
    },
    {
      method: 'POST', path: '/composer/project', op: 'composer.project',
      handle: async ({ body, session, signal }) => composer.setProject(await session(), textField((await body()).projectId), signal),
    },
    {
      method: 'POST', path: '/composer/knowledge', op: 'composer.knowledge',
      handle: async ({ body, session, signal }) => composer.setKnowledge(await session(), (await body()).knowledgeRefs, signal),
    },
    {
      method: 'GET', path: '/composer/knowledge-options', op: 'composer.knowledgeOptions',
      handle: async ({ params, signal }) => ({ options: await composer.knowledgeOptions(required(params, 'session'), scopeOf(params), signal) }),
    },
    {
      method: 'GET', path: '/references', op: 'composer.references',
      handle: async ({ params, signal }) => ({ items: await composer.references(required(params, 'session'), params.get('q')?.trim() ?? '', params.get('type') ?? '', signal) }),
    },
    {
      method: 'GET', path: '/references/catalog', op: 'composer.referenceCatalog',
      handle: ({ params, signal }) => composer.referenceCatalog(required(params, 'session'), scopeOf(params), signal),
    },

    // —— call log ——
    { method: 'GET', path: '/calls', op: 'calls.list', handle: ({ params, signal }) => deps.calls.turns(required(params, 'session'), signal) },
    { method: 'GET', path: '/calls/turn', op: 'calls.turn', handle: ({ params, signal }) => deps.calls.turn(required(params, 'session'), required(params, 'generation'), signal) },

    // —— conversation panel ——
    {
      method: 'GET', path: '/conversation', op: 'conversation.read',
      handle: async ({ params }) => {
        if (!configured()) return { configured: false }
        const { value, stale } = await conversation.views.read(required(params, 'session'))
        return { configured: true, stale, ...value }
      },
    },
    { method: 'GET', path: '/run', op: 'run.read', handle: ({ params, signal }) => conversation.run(required(params, 'session'), required(params, 'id'), signal) },
    { method: 'GET', path: '/run/logs', op: 'run.logs', handle: ({ params, signal }) => conversation.runLogs(required(params, 'session'), required(params, 'id'), params.get('node') ?? '', signal) },
    { method: 'GET', path: '/run/artifact', op: 'run.artifact', handle: ({ params, signal }) => conversation.artifact(required(params, 'session'), required(params, 'id'), required(params, 'artifact'), signal) },
    {
      method: 'GET', path: '/attachment', op: 'attachment.read',
      handle: async ({ params, signal }) => fileResponse(await conversation.attachment(required(params, 'session'), required(params, 'id'), signal)),
    },
    {
      method: 'GET', path: '/run/artifact/raw', op: 'run.artifactRaw',
      handle: async ({ params, signal }) => fileResponse(await conversation.artifactRaw(required(params, 'session'), required(params, 'id'), required(params, 'artifact'), signal)),
    },
    { method: 'GET', path: '/workflow', op: 'workflow.read', handle: ({ params, signal }) => conversation.workflow(required(params, 'session'), required(params, 'id'), signal) },
    { method: 'GET', path: '/changes/diff', op: 'changes.diff', handle: ({ params, signal }) => conversation.diff(required(params, 'session'), required(params, 'path'), signal) },
    {
      method: 'POST', path: '/run/action', op: 'run.action',
      handle: async ({ body, session, signal }) => {
        const input = await body()
        return conversation.act(await session(), {
          runId: textField(input.runId), action: textField(input.action), nodeId: textField(input.nodeId),
          reason: textField(input.reason), targetId: textField(input.targetId),
        }, signal)
      },
    },
    {
      method: 'POST', path: '/confirm', op: 'confirm',
      handle: async ({ body, session, signal }) => {
        const input = await body()
        const dshSessionId = await session()
        const sessionId = assistantSessionId(dshSessionId)
        try {
          switch (input.kind) {
            case 'draft':
              return await drafts.apply(sessionId, indexField(input.messageIndex), indexField(input.draftIndex), (input.expected && typeof input.expected === 'object' ? input.expected : undefined) as Operation | undefined, signal)
            case 'proposal':
              return await drafts.decideProposal(sessionId, indexField(input.messageIndex), indexField(input.draftIndex), textField(input.decision), signal)
            case 'native':
              return await drafts.decideNative(sessionId, textField(input.approvalId), textField(input.decision), signal)
            case 'receipt':
              return await drafts.retryReceipt(sessionId, indexField(input.messageIndex), indexField(input.draftIndex))
            case 'continue':
              // Empty when another page already took it: send nothing then.
              return drafts.claimContinuation(sessionId, indexField(input.messageIndex), indexField(input.draftIndex)) ?? {}
            default:
              throw new PluginError('plugin.invalid_input', msg('error.kind'))
          }
        } finally {
          conversation.forget(dshSessionId)
          composer.forget(dshSessionId)
        }
      },
    },
  ]
}
