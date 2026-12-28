import { join } from 'node:path'
import { Config, dshHome, dshVersion, resolveSettings, tokenRefOf, workspaceDirectory, type Settings } from './config.js'
import { apiRoutes } from './api.js'
import { registrations } from './http/routes.js'
import { shadowCommands } from './commands.js'
import { CallLogService } from './services/calls.js'
import { LoopForgeModels, PROVIDER, type ImageRef } from './llm/adapter.js'
import { LoopForgeClient } from './loopforge/client.js'
import { ensureWorkspace, LoopForgeWorkspace, type SessionLike, type WorkspaceRegistry } from './routing.js'
import { CatalogService, DEFAULT_MODEL } from './services/catalog.js'
import { ComposerService } from './services/composer.js'
import { ConversationService } from './services/conversation.js'
import { Drafts } from './services/drafts.js'
import { MachineService } from './services/machines.js'
import { TokenSource, type CredentialsService } from './token.js'
import { TraceStore } from './trace.js'
import { msg } from './i18n.js'

export const name = 'loopforge-dsh'
export { Config }

/* eslint-disable @typescript-eslint/no-explicit-any */
type Ctx = any

export function apply(ctx: Ctx, config: Record<string, unknown> = {}) {
  const logger = ctx.logger?.('loopforge') ?? console
  const traces = new TraceStore()
  let credentials: CredentialsService | undefined
  let attachments: { imageHostPath(ref: ImageRef): string | undefined } | undefined
  let connectionKey: string | undefined
  let adapterHandle: { replace(providers: string[]): void } | undefined

  const token = new TokenSource(() => tokenRefOf(config), () => credentials, process.env, () => onConnectionChange())
  const settings = (): Settings => resolveSettings(config, process.env, token.current())
  const client = () => new LoopForgeClient(settings(), traces)

  const drafts = new Drafts(client, { file: join(dshHome(), 'loopforge', 'receipts.json') })
  const catalog = new CatalogService(client)
  const machines = new MachineService(client)
  const composer = new ComposerService(client, settings, catalog, machines)
  const conversation = new ConversationService(client, drafts, () => settings().studioUrl)
  const calls = new CallLogService(client, traces)
  const workspace = new LoopForgeWorkspace(workspaceDirectory(config))

  // A new address or token makes every cached LoopForge reading wrong.
  function onConnectionChange() {
    const current = settings()
    const key = `${current.baseUrl}\n${current.token ?? ''}`
    if (key === connectionKey) return
    const first = connectionKey === undefined
    connectionKey = key
    if (!first) {
      catalog.reset()
      machines.reset()
      composer.reset()
      conversation.reset()
      adapterHandle?.replace([PROVIDER])
    }
    if (current.baseUrl && current.token) void composer.prewarm()
  }

  const models = new LoopForgeModels({
    client,
    catalog,
    drafts,
    traces,
    approvalOf: dshSessionId => composer.approvalMode(dshSessionId),
    placeOf: async (dshSessionId, signal) => {
      await composer.settled(dshSessionId)
      const place = composer.draftPlace(dshSessionId)
      const execution = await machines.targetFor(settings().runnerId, place.projectId, signal)
      return { projectId: place.projectId, knowledgeRefs: place.knowledgeRefs, execution }
    },
    imagePath: ref => attachments?.imageHostPath(ref),
    onTurn: dshSessionId => {
      conversation.forget(dshSessionId)
      composer.forget(dshSessionId)
    },
  })

  void token.refresh().catch(() => {})
  ctx.inject(['attachments'], (scoped: Ctx) => {
    attachments = scoped.attachments
    scoped.effect(() => () => { attachments = undefined }, 'loopforge-dsh: attachments')
  })
  ctx.inject(['credentials'], (scoped: Ctx) => {
    credentials = scoped.credentials
    void token.refresh().catch(() => {})
    scoped.on('credentials/reference-updated', (ref: string) => {
      if (ref === token.reference || ref === tokenRefOf(config)) void token.refresh().catch(() => {})
    })
    scoped.effect(() => () => {
      credentials = undefined
      void token.refresh().catch(() => {})
    }, 'loopforge-dsh: credentials')
  })
  ctx.on('loader/volatile-update', () => {
    void token.refresh().catch(() => {})
    onConnectionChange()
    composer.states.clear()
  })

  ctx.inject(['llm'], (scoped: Ctx) => {
    adapterHandle = scoped.llm.registerAdapter([PROVIDER], models)
  })

  // DSH commands that drive DSH's own loop are shadowed on LoopForge agents.
  ctx.on('agent/created', ({ agent }: { agent: { session: SessionLike; ctx: Ctx } }) => {
    if (!workspace.owns(agent.session)) return
    agent.ctx.inject(['commands'], (scoped: Ctx) => shadowCommands(scoped.commands))
  })

  // Sessions in the LoopForge folder are answered by LoopForge: keep a
  // LoopForge model the person picked, otherwise use LoopForge's default.
  ctx.on('agent/request', async ({ agent }: { agent: { session: SessionLike & { append(type: string, data: unknown): void } } }, next: () => Promise<{ provider: string; model: string }>) => {
    const call = await next()
    if (!workspace.owns(agent.session)) {
      // LoopForge answers only in its folder; elsewhere DSH behaves as without the plugin.
      if (call.provider === PROVIDER) throw new Error(msg('error.wrongFolder'))
      return call
    }
    if (call.provider === PROVIDER) return call
    const preferred = (await catalog.get().catch(() => undefined))?.preferred.model ?? DEFAULT_MODEL
    const routed = { ...call, provider: PROVIDER, model: preferred }
    agent.session.append('model/selection', { provider: routed.provider, model: routed.model })
    return routed
  })

  ctx.inject(['workspaceRegistry'], (scoped: Ctx) => {
    const registry = scoped.workspaceRegistry as WorkspaceRegistry
    ensureWorkspace(registry, workspace.directory)
      .then(entity => workspace.attach(entity))
      .catch(error => logger.warn?.(`LoopForge workspace unavailable: ${error?.message ?? error}`))
  })

  const ready = () => token.refresh().catch(() => undefined)
  ctx.inject(['connection'], (scoped: Ctx) => {
    const routes = apiRoutes({
      settings, client, traces, composer, conversation, drafts, machines, calls,
      workspace: () => ({ id: workspace.id, path: workspace.directory }),
      hostVersion: dshVersion,
    })
    for (const route of registrations(routes, traces, ready)) {
      scoped.effect(() => scoped.connection.fetch.register(route), `loopforge-dsh: ${route.path}`)
    }
  })
}
