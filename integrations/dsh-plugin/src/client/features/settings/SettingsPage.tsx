import { useEffect, useId, useMemo, useState, type ReactNode } from 'react'
import { request } from '../../core/api'
import type { Status } from '../../core/core'
import { errorReport, fullReport } from '../../core/diagnostics'
import { LfError } from '../../core/errors'
import { Resource, useResource } from '../../core/resource'
import { useStore } from '../../core/store'
import { CopyButton, ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, Cloud, External, Eye, EyeOff, Machine, Person, Project, Refresh, Shield, Spinner } from '../../ui/icons'
import { Delayed } from '../../ui/overlay'
import { useLf } from '../../ui/root'
import { Select, type Option } from '../../ui/Select'
import type { SettingsController, SettingsState } from './controller'

interface Machines {
  cloud: { configured: boolean; online: number }
  machines: { id: string; name: string; online: boolean; lastSeenAt?: string }[]
  selected: { runnerId: string; found: boolean; online: boolean }
}
// React 18 passes `inert` through only as a string attribute.
const inert = (on: boolean) => (on ? ({ inert: '' } as Record<string, string>) : {})

interface TraceSummary { traceId: string; at: string; op: string; error?: { code: string; message: string } }

const OP_NAMES: Record<string, string> = {
  'llm.turn': '对话轮次', 'settings.status': '测试连接', 'settings.machines': '读取执行机器', 'settings.projects': '读取项目', 'settings.save': '保存配置',
  'composer.read': '读取输入框状态', 'composer.project': '选择项目', 'composer.approval': '设置审批方式', 'composer.knowledge': '关联知识库', 'composer.references': '@ 搜索',
  'conversation.read': '读取面板', 'confirm': '确认操作', 'run.action': '门禁操作', 'run.read': '读取运行', 'run.logs': '读取日志', 'run.artifact': '读取产物',
}

export function SettingsPage({ controller }: { controller: SettingsController }) {
  const { t, core } = useLf()
  const state = useStore(controller.store)
  const status = useResource(core.status)
  const connected = !!status.data?.ok
  const dirty = controller.isDirty(state)
  const invalid = controller.invalid(state)
  const writable = state.form.writable !== false
  const disabled = !writable || state.saving

  const machines = useMemo(() => core.resource('settings:machines', () => new Resource<Machines>({
    load: signal => request<Machines>('/settings/machines', { signal, op: 'settings.machines' }),
    persistKey: 'loopforge.v2.machines',
  })), [core])
  const projects = useMemo(() => core.resource('settings:projects', () => new Resource<{ projects: { id: string; name: string }[] }>({
    load: signal => request('/settings/projects', { signal, op: 'settings.projects' }),
    persistKey: 'loopforge.v2.projects',
  })), [core])

  // A save changes what LoopForge answers, but the Host applies the new values
  // a moment later: check again until the status reflects the saved address.
  const savedUrl = String(state.form.value?.baseUrl ?? '').replace(/\/+$/u, '')
  useEffect(() => {
    if (!state.savedAt) return
    let cancelled = false
    void (async () => {
      for (const delay of [0, 400, 800, 1600, 3200]) {
        await new Promise(resolve => window.setTimeout(resolve, delay))
        if (cancelled) return
        await core.status.refresh({ force: true })
        const current = core.status.get().data
        if (!savedUrl || current?.baseUrl === savedUrl) return
      }
    })()
    return () => { cancelled = true }
  }, [state.savedAt, savedUrl, core])

  return (
    <div className="lfs">
      {!writable ? <p className="lfs-note">{t('settings.readonly')}</p> : null}

      <Section title={t('settings.section.connection')}>
        <UrlField controller={controller} state={state} field="baseUrl" label={t('settings.url')} disabled={disabled}
          hint={!controller.display(state, 'baseUrl').trim() && status.data?.baseUrl ? t('settings.url.ambient', { url: status.data.baseUrl }) : t('settings.url.hint')}
          invalid={invalid.includes('baseUrl')} />
        <TokenField controller={controller} state={state} status={status.data} />
        <Row label={t('settings.status')}>
          <ConnectionStatus status={status.data} loading={status.loading} error={status.error} dirty={dirty} onTest={() => core.status.refresh({ force: true })} />
        </Row>
        <Advanced label={t('settings.advanced')}>
          <UrlField controller={controller} state={state} field="studioUrl" label={t('settings.studio')} hint={t('settings.studio.hint')} disabled={disabled} invalid={invalid.includes('studioUrl')} />
        </Advanced>
      </Section>

      <Section title={t('settings.section.execution')} locked={!connected} lockedText={t('settings.needsConnection')}>
        <MachineField controller={controller} state={state} resource={connected ? machines : undefined} disabled={disabled || !connected} />
      </Section>

      <Section title={t('settings.section.defaults')} locked={!connected} lockedText={t('settings.needsConnection')}>
        <ProjectField controller={controller} state={state} resource={connected ? projects : undefined} disabled={disabled || !connected} />
        <ApprovalField controller={controller} state={state} disabled={disabled} />
      </Section>

      <SaveBar controller={controller} state={state} dirty={dirty} blocked={invalid.length > 0} />

      <Section title={t('settings.section.diagnostics')}>
        <Diagnostics version={status.data?.version ?? ''} dsh={status.data?.dsh ?? ''} />
      </Section>
    </div>
  )
}

function Section({ title, children, locked, lockedText }: { title: string; children: ReactNode; locked?: boolean; lockedText?: string }) {
  return (
    <section className={`lfs-section${locked ? ' is-locked' : ''}`} aria-label={title}>
      <h3 className="lfs-section-title">{title}{locked ? <span className="lfs-locked">{lockedText}</span> : null}</h3>
      <div className="lfs-card">{children}</div>
    </section>
  )
}

function Row({ label, htmlFor, hint, children, error }: { label: string; htmlFor?: string; hint?: ReactNode; children: ReactNode; error?: string }) {
  return (
    <div className="lfs-row">
      <label className="lfs-label" htmlFor={htmlFor}>{label}</label>
      <div className="lfs-control">
        {children}
        {error ? <p className="lfs-hint is-error" role="alert">{error}</p> : hint ? <p className="lfs-hint">{hint}</p> : null}
      </div>
    </div>
  )
}

function Advanced({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <div className={`lfs-advanced${open ? ' is-open' : ''}`}>
      <button type="button" className="lfs-advanced-toggle" aria-expanded={open} onClick={() => setOpen(value => !value)}>
        <ChevronRight size={14} className="lfs-advanced-chevron" />{label}
      </button>
      <div className="lfs-advanced-body" {...inert(!open)}><div>{children}</div></div>
    </div>
  )
}

function UrlField({ controller, state, field, label, hint, disabled, invalid }: { controller: SettingsController; state: SettingsState; field: 'baseUrl' | 'studioUrl'; label: string; hint: string; disabled: boolean; invalid: boolean }) {
  const { t } = useLf()
  const id = useId()
  const overridden = !!state.form.user && field in state.form.user
  return (
    <Row label={label} htmlFor={id} hint={hint} error={invalid ? t('settings.url.invalid') : undefined}>
      <input id={id} className="lf-input" type="url" inputMode="url" spellCheck={false} autoComplete="off" placeholder="https://"
        value={controller.display(state, field)} disabled={disabled} aria-invalid={invalid}
        onChange={event => controller.edit(field, event.target.value)} data-overridden={overridden || undefined} />
    </Row>
  )
}

function TokenField({ controller, state, status }: { controller: SettingsController; state: SettingsState; status?: Status }) {
  const { t } = useLf()
  const id = useId()
  const [reveal, setReveal] = useState(false)
  const draft = state.drafts.token ?? ''
  const configured = state.credential.configured || !!status?.hasToken
  const studio = status?.studioUrl || controller.display(state, 'baseUrl').trim().replace(/\/+$/u, '')
  const warn = draft.trim() && !draft.trim().startsWith('afp_') ? t('settings.token.prefix') : undefined
  return (
    <Row label={t('settings.token')} htmlFor={id}
      hint={<>
        {state.credential.writable ? t('settings.token.hint', { ref: state.credential.ref }) : t('settings.token.readonly', { ref: state.credential.ref })}
        {studio ? <> <a className="lfs-link" href={`${studio}/#access`} target="_blank" rel="noopener noreferrer">{t('settings.token.apply')}<External size={12} /></a></> : null}
      </>}
      error={warn}>
      <div className="lf-input-wrap">
        <span className={`lfs-token-state${configured ? ' is-on' : ''}`} aria-hidden><Shield size={14} /></span>
        <input id={id} className="lf-input lfs-token" type={reveal ? 'text' : 'password'} autoComplete="off" spellCheck={false}
          placeholder={configured ? t('settings.token.configured') : t('settings.token.empty')}
          value={draft} disabled={!state.credential.writable || state.saving}
          onChange={event => controller.edit('token', event.target.value)} />
        {draft ? (
          <button type="button" className="lf-btn is-ghost is-sm lf-input-tail" aria-label={reveal ? 'hide' : 'show'} onClick={() => setReveal(value => !value)}>
            {reveal ? <EyeOff size={14} /> : <Eye size={14} />}
          </button>
        ) : null}
      </div>
    </Row>
  )
}

function ConnectionStatus({ status, loading, error, dirty, onTest }: { status?: Status; loading: boolean; error?: LfError; dirty: boolean; onTest: () => void }) {
  const { t } = useLf()
  let tone = 'idle'
  let text = t('settings.status.unconfigured')
  if (loading && !status) { tone = 'busy'; text = t('settings.status.checking') }
  else if (status?.ok) { tone = 'ok'; text = status.projects ? t('settings.status.ok', { count: status.projects }) : t('settings.status.okEmpty') }
  else if (status?.configured && status.error) {
    tone = 'err'
    const code = status.error.code
    text = code === 'auth.rejected' ? '访问密钥被拒绝' : code === 'auth.forbidden' ? '这个账号没有权限' : code.startsWith('net.') ? '连不上 LoopForge' : '连接失败'
  }
  const failure = error ?? (status?.configured && !status.ok && status.error
    ? new LfError({ code: status.error.code, message: status.error.message, traceId: status.error.traceId, actions: status.error.code === 'auth.rejected' ? ['open_studio'] : [] }, 'settings.status')
    : undefined)
  return (
    <div className="lfs-status" aria-live="polite">
      <div className="lfs-status-line">
        <span className={`lf-dot is-${loading ? 'busy' : tone}${tone === 'ok' ? ' is-live' : ''}`} key={`${tone}-${loading}`} />
        <span className="lfs-status-text">{loading && status ? t('settings.status.checking') : text}</span>
        <button type="button" className="lf-btn is-sm" onClick={onTest} disabled={loading || dirty} title={dirty ? t('settings.test.dirty') : undefined}>
          {loading ? <Spinner size={12} /> : <Refresh size={13} />}{t('settings.test')}
        </button>
      </div>
      {failure && !loading ? <ErrorNotice error={failure} op="settings.status" onRetry={onTest} /> : null}
    </div>
  )
}

function MachineField({ controller, state, resource, disabled }: { controller: SettingsController; state: SettingsState; resource?: Resource<Machines>; disabled: boolean }) {
  const { t } = useLf()
  const id = useId()
  const { data, loading, error } = useResource(resource)
  const value = controller.display(state, 'runnerId')
  const options: Option[] = [
    {
      value: '',
      label: t('settings.machine.cloud'),
      icon: <Cloud />,
      meta: data ? (data.cloud.configured ? <span className="lf-badge is-ok">{t('settings.machine.cloudOnline', { count: data.cloud.online })}</span> : <span className="lf-badge">{t('settings.machine.cloudUnconfigured')}</span>) : undefined,
    },
    ...(data?.machines ?? []).map(machine => ({
      value: machine.id,
      label: machine.name,
      icon: <Machine />,
      meta: <><span className={`lf-dot is-${machine.online ? 'ok' : 'idle'}`} />{machine.online ? t('settings.machine.online') : t('settings.machine.offline')}</>,
    })),
  ]
  if (value && data && !data.machines.some(machine => machine.id === value)) {
    options.push({ value, label: value, icon: <Machine />, meta: <span className="lf-badge is-warn">{t('settings.machine.missing')}</span> })
  }
  const picked = data?.machines.find(machine => machine.id === value)
  return (
    <Row label={t('settings.machine')} htmlFor={id}
      hint={<>{t('settings.machine.hint')} <button type="button" className="lf-btn is-link lfs-inline" onClick={() => resource?.refresh()} disabled={loading || !resource}>{loading ? <Spinner size={11} /> : <Refresh size={12} />}{t('settings.machine.refresh')}</button></>}>
      {resource && !data && loading ? <Delayed><span className="lf-skeleton" style={{ height: 28, borderRadius: 8 }} /></Delayed> : (
        <Select id={id} label={t('settings.machine')} value={value} options={options} disabled={disabled} onChange={next => controller.edit('runnerId', next)} />
      )}
      {picked && !picked.online ? <p className="lfs-hint is-warn">{t('settings.machine.offlineWarn')}</p> : null}
      {resource && data && !data.machines.length ? <p className="lfs-hint">{t('settings.machine.empty')}</p> : null}
      {resource && error && !loading ? <ErrorNotice compact error={error} op="settings.machines" onRetry={() => resource.refresh()} /> : null}
    </Row>
  )
}

function ProjectField({ controller, state, resource, disabled }: { controller: SettingsController; state: SettingsState; resource?: Resource<{ projects: { id: string; name: string }[] }>; disabled: boolean }) {
  const { t } = useLf()
  const id = useId()
  const { data, error, loading } = useResource(resource)
  const value = controller.display(state, 'projectId')
  const options: Option[] = [
    { value: '', label: t('settings.project.unset'), icon: <Person /> },
    ...(data?.projects ?? []).map(project => ({ value: project.id, label: project.name, description: project.id !== project.name ? project.id : undefined, icon: <Project /> })),
  ]
  return (
    <Row label={t('settings.project')} htmlFor={id} hint={t('settings.project.hint')}>
      <Select id={id} label={t('settings.project')} value={value} options={options} disabled={disabled} searchable={options.length > 8}
        searchPlaceholder={t('place.project.search')} emptyText={t('place.project.none')} onChange={next => controller.edit('projectId', next)} />
      {resource && error && !loading ? <ErrorNotice compact error={error} op="settings.projects" onRetry={() => resource.refresh()} /> : null}
    </Row>
  )
}

function ApprovalField({ controller, state, disabled }: { controller: SettingsController; state: SettingsState; disabled: boolean }) {
  const { t } = useLf()
  const id = useId()
  const options: Option[] = [
    { value: '', label: t('settings.approval.inherit') },
    ...(['confirm', 'assisted', 'auto'] as const).map(mode => ({ value: mode, label: t(`approval.${mode}`), description: t(`approval.${mode}.desc`) })),
  ]
  return (
    <Row label={t('settings.approval')} htmlFor={id} hint={t('settings.approval.hint')}>
      <Select id={id} label={t('settings.approval')} value={controller.display(state, 'approvalMode')} options={options} disabled={disabled} onChange={next => controller.edit('approvalMode', next)} />
    </Row>
  )
}

function SaveBar({ controller, state, dirty, blocked }: { controller: SettingsController; state: SettingsState; dirty: boolean; blocked: boolean }) {
  const { t } = useLf()
  const [justSaved, setJustSaved] = useState(false)
  useEffect(() => {
    if (!state.savedAt) return
    setJustSaved(true)
    const timer = window.setTimeout(() => setJustSaved(false), 1800)
    return () => window.clearTimeout(timer)
  }, [state.savedAt])
  const shown = dirty || state.saving || state.conflict || !!state.error || justSaved
  return (
    <div className={`lfs-savebar${shown ? ' is-shown' : ''}`} aria-hidden={!shown} {...inert(!shown)}>
      <div className="lfs-savebar-inner">
        {state.conflict ? <ErrorNotice tone="warn" compact error={new LfError({ code: 'settings.conflict', message: t('settings.conflict') })} op="settings.save" /> : null}
        {state.error ? <ErrorNotice compact error={state.error} op="settings.save" onRetry={() => controller.save()} /> : null}
        <span className="lfs-savebar-state">{justSaved && !dirty ? <span className="lfs-saved">{t('settings.saved')}</span> : null}</span>
        <button type="button" className="lf-btn" onClick={() => controller.discard()} disabled={!dirty || state.saving}>{t('settings.discard')}</button>
        <button type="button" className="lf-btn is-primary" onClick={() => controller.save()} disabled={!dirty || blocked || state.saving}>
          {state.saving ? <><Spinner size={12} />{t('settings.saving')}</> : t('settings.save')}
        </button>
      </div>
    </div>
  )
}

function Diagnostics({ version, dsh }: { version: string; dsh: string }) {
  const { t, core } = useLf()
  const resource = useMemo(() => core.resource('settings:diagnostics', () => new Resource<{ traces: TraceSummary[] }>({
    load: signal => request('/diagnostics/traces', { signal, query: { limit: 8, errorsOnly: '1' }, op: 'diagnostics.list' }),
    interval: 15_000,
  })), [core])
  const { data } = useResource(resource)
  const traces = data?.traces ?? []
  return (
    <div className="lfs-diag">
      <div className="lfs-diag-head">
        <span className="lfs-diag-version">{t('settings.diag.versions', { plugin: version || '—', dsh: dsh || '—' })}</span>
        <CopyButton text={fullReport} label={t('settings.diag.copyAll')} />
      </div>
      {traces.length ? (
        <ul className="lfs-diag-list">
          {traces.map(trace => (
            <li key={trace.traceId} className="lfs-diag-item">
              <time className="lfs-diag-time" dateTime={trace.at}>{new Date(trace.at).toLocaleTimeString()}</time>
              <span className="lfs-diag-what">
                <span>{OP_NAMES[trace.op] ?? trace.op}</span>
                <span className="lfs-diag-msg">{trace.error?.message}</span>
              </span>
              <CopyButton className="lf-btn is-ghost is-sm" label="" text={() => errorReport(new LfError({ code: trace.error?.code ?? 'unknown', message: trace.error?.message ?? '', traceId: trace.traceId }), { op: OP_NAMES[trace.op] ?? trace.op })} />
            </li>
          ))}
        </ul>
      ) : <p className="lfs-hint">{t('settings.diag.empty')}</p>}
      <p className="lfs-hint">{t('settings.diag.hint')}</p>
    </div>
  )
}
