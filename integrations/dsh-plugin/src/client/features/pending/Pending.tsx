import { useEffect, useId, useMemo, useState, type ReactNode } from 'react'
import { toLfError, type LfError } from '../../core/errors'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, Shield, Spinner, Warn } from '../../ui/icons'
import { useLf } from '../../ui/root'
import { Select } from '../../ui/Select'
import type { LfCore } from '../../core/core'
import {
  claimContinuation, confirmDraft, decideNative, decideProposal, fetchRun, pendingSummary, retryReceipt, runAction, sendAsPerson,
  type ConversationView, type Draft, type PendingItem, type RunDetail,
} from '../conversation/model'

/** One action button with its own busy state; failures stay on the card. */
function useAction() {
  const [busy, setBusy] = useState<string>()
  const [error, setError] = useState<LfError>()
  const run = async (name: string, work: () => Promise<unknown>) => {
    setBusy(name)
    setError(undefined)
    try {
      await work()
    } catch (failure) {
      setError(toLfError(failure, 'confirm'))
    } finally {
      setBusy(undefined)
    }
  }
  return { busy, error, run, clear: () => setError(undefined) }
}

function ActionButton({ busy, name, label, busyLabel, onClick, tone, disabled }: { busy?: string; name: string; label: string; busyLabel: string; onClick: () => void; tone?: 'primary' | 'danger'; disabled?: boolean }) {
  return (
    <button type="button" className={`lf-btn is-sm${tone === 'primary' ? ' is-primary' : tone === 'danger' ? ' is-danger' : ''}`} disabled={!!busy || disabled} onClick={onClick}>
      {busy === name ? <><Spinner size={11} />{busyLabel}</> : label}
    </button>
  )
}

function Card({ tone = 'warn', icon, eyebrow, title, children, actions, error, sessionId, onRetry }: {
  tone?: 'warn' | 'accent'
  icon: ReactNode
  eyebrow: ReactNode
  title: ReactNode
  children?: ReactNode
  actions: ReactNode
  error?: LfError
  sessionId: string
  onRetry?: () => void
}) {
  return (
    <article className={`lfq-card is-${tone}`}>
      <header className="lfq-head">
        <span className="lfq-icon">{icon}</span>
        <div className="lfq-titles">
          <span className="lfq-eyebrow">{eyebrow}</span>
          <h4 className="lfq-title">{title}</h4>
        </div>
      </header>
      {children ? <div className="lfq-body">{children}</div> : null}
      {error ? <ErrorNotice error={error} op="confirm" session={sessionId} onRetry={onRetry} /> : null}
      <footer className="lfq-actions">{actions}</footer>
    </article>
  )
}

function Params({ value }: { value: unknown }) {
  const { t } = useLf()
  const [open, setOpen] = useState(false)
  if (value === undefined || value === null || (typeof value === 'object' && !Object.keys(value as object).length)) return null
  return (
    <div className={`lfq-params${open ? ' is-open' : ''}`}>
      <button type="button" className="lfq-params-toggle" aria-expanded={open} onClick={() => setOpen(v => !v)}><ChevronRight size={12} />{t('pending.params')}</button>
      {open ? <pre className="lfq-code">{JSON.stringify(value, null, 2)}</pre> : null}
    </div>
  )
}

function summaryOf(draft: Draft): string {
  const body = draft.body ?? {}
  const picks = ['title', 'name', 'input', 'workflowId', 'projectId', 'nodeId', 'reason'].filter(key => typeof body[key] === 'string' && body[key])
  return picks.slice(0, 3).map(key => `${key}: ${String(body[key]).slice(0, 60)}`).join(' · ')
}

export function PendingList({ sessionId, items, onChanged }: { sessionId: string; items: PendingItem[]; onChanged: () => void }) {
  const { t } = useLf()
  const groups = [
    { kind: 'native', title: t('pending.group.native'), hint: t('pending.group.nativeHint') },
    { kind: 'gate', title: t('pending.group.gate'), hint: '' },
    { kind: 'draft', title: t('pending.group.draft'), hint: '' },
  ] as const
  return (
    <div className="lfq-list">
      {groups.map(group => {
        const list = items.filter(item => item.kind === group.kind)
        if (!list.length) return null
        return (
          <section key={group.kind} className="lfq-group" aria-label={group.title}>
            <h3 className="lfq-group-title">{group.title}<span className="lf-badge is-warn">{list.length}</span>{group.hint ? <span className="lfq-group-hint">{group.hint}</span> : null}</h3>
            {list.map(item => (
              <div key={item.key} className="lfq-enter">
                {item.kind === 'native' ? <NativeCard sessionId={sessionId} item={item} onChanged={onChanged} /> : null}
                {item.kind === 'gate' ? <GateCard sessionId={sessionId} item={item} onChanged={onChanged} /> : null}
                {item.kind === 'draft' ? <DraftCard sessionId={sessionId} draft={item.draft} onChanged={onChanged} /> : null}
              </div>
            ))}
          </section>
        )
      })}
    </div>
  )
}

function NativeCard({ sessionId, item, onChanged }: { sessionId: string; item: Extract<PendingItem, { kind: 'native' }>; onChanged: () => void }) {
  const { t } = useLf()
  const action = useAction()
  const decide = (decision: 'allow' | 'deny') => action.run(decision, async () => { await decideNative(sessionId, item.approval.id, decision); onChanged() })
  return (
    <Card icon={<Shield size={16} />} eyebrow={item.approval.tool} title={item.approval.summary || item.approval.tool} error={action.error} sessionId={sessionId}
      actions={<>
        <ActionButton busy={action.busy} name="deny" label={t('pending.deny')} busyLabel={t('pending.denying')} onClick={() => decide('deny')} />
        <ActionButton busy={action.busy} name="allow" label={t('pending.allow')} busyLabel={t('pending.allowing')} tone="primary" onClick={() => decide('allow')} />
      </>}>
      <p className="lfq-text">{t('pending.nativeText')}</p>
      <Params value={item.approval.input} />
    </Card>
  )
}

function DraftCard({ sessionId, draft, onChanged }: { sessionId: string; draft: Draft; onChanged: () => void }) {
  const { core, t } = useLf()
  const action = useAction()
  const proposal = !!draft.proposal
  const confirm = () => action.run('confirm', async () => {
    const outcome = await confirmDraft(sessionId, draft)
    onChanged()
    if (!outcome.alreadyDone && outcome.continuation) await sendAsPerson(core, sessionId, outcome.continuation)
  })
  const writeBack = () => action.run('writeBack', async () => { await retryReceipt(sessionId, draft); onChanged() })
  const summary = summaryOf(draft)
  const badge = draft.receipt === 'failed'
    ? <span className="lf-badge is-warn">{t('pending.writeBackFailedBadge')}</span>
    : draft.receipt === 'syncing' ? <span className="lf-badge is-accent">{t('pending.syncingBadge')}</span> : null
  return (
    <Card tone="accent" icon={<span className="lfq-glyph">✓</span>} eyebrow={<>{draft.tool}{badge}</>}
      title={draft.label} error={action.error} sessionId={sessionId} onRetry={draft.receipt === 'failed' ? writeBack : confirm}
      actions={draft.receipt === 'syncing' ? <span className="lfq-text">{t('pending.syncing')}</span> : draft.receipt === 'failed' ? <>
        <span className="lfq-text">{t('pending.writeBackFailed')}</span>
        <ActionButton busy={action.busy} name="writeBack" label={t('pending.writeBack')} busyLabel={t('pending.writingBack')} tone="primary" onClick={writeBack} />
      </> : <>
        {proposal ? <ActionButton busy={action.busy} name="muted" label={t('pending.mute')} busyLabel={t('pending.working')} onClick={() => action.run('muted', async () => { await decideProposal(sessionId, draft, 'muted'); onChanged() })} /> : null}
        {proposal ? <ActionButton busy={action.busy} name="declined" label={t('pending.decline')} busyLabel={t('pending.working')} onClick={() => action.run('declined', async () => { await decideProposal(sessionId, draft, 'declined'); onChanged() })} /> : null}
        <ActionButton busy={action.busy} name="confirm" label={t('pending.confirm')} busyLabel={t('pending.confirming')} tone="primary" onClick={confirm} />
      </>}>
      {summary ? <p className="lfq-text lfq-mono">{summary}</p> : null}
      {draft.review ? <p className="lfq-review"><strong>{t('pending.review')}</strong>{draft.review}</p> : null}
      {draft.warnings?.map(warning => <p key={warning} className="lfq-warn"><Warn size={13} />{warning}</p>)}
      {draft.saveError ? <p className="lfq-warn"><Warn size={13} />{draft.saveError}</p> : null}
      <Params value={{ path: draft.path, query: draft.query, body: draft.body }} />
    </Card>
  )
}

function GateCard({ sessionId, item, onChanged }: { sessionId: string; item: Extract<PendingItem, { kind: 'gate' }>; onChanged: () => void }) {
  const { core, t } = useLf()
  const action = useAction()
  const [detail, setDetail] = useState<RunDetail>()
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const [target, setTarget] = useState('')
  const reasonId = useId()
  useEffect(() => {
    const controller = new AbortController()
    fetchRun(sessionId, item.run.id, controller.signal).then(setDetail, () => {})
    return () => controller.abort()
  }, [sessionId, item.run.id])
  const upstream = useMemo(() => {
    const index = detail?.nodes.findIndex(node => node.id === item.nodeId) ?? -1
    return index > 0 ? detail!.nodes.slice(0, index) : []
  }, [detail, item.nodeId])
  const outputs = detail?.artifacts.filter(artifact => upstream.some(node => node.id === artifact.nodeId)) ?? []

  const approve = () => action.run('approve', async () => {
    if (item.draft) {
      const outcome = await confirmDraft(sessionId, item.draft)
      onChanged()
      if (!outcome.alreadyDone && outcome.continuation) await sendAsPerson(core, sessionId, outcome.continuation)
    } else {
      await runAction(sessionId, { runId: item.run.id, action: 'approve', nodeId: item.nodeId })
      onChanged()
    }
  })
  const reject = () => action.run('reject', async () => {
    await runAction(sessionId, { runId: item.run.id, action: 'reject', nodeId: item.nodeId, reason: reason.trim(), targetId: target || undefined })
    setRejecting(false)
    onChanged()
  })
  return (
    <Card icon={<span className="lfq-glyph">⏸</span>} eyebrow={<>{item.run.workflowName} · {t('pending.step', { step: item.step, total: item.run.progress.total })}</>} title={item.nodeName}
      error={action.error} sessionId={sessionId}
      actions={rejecting ? <>
        <button type="button" className="lf-btn is-sm" onClick={() => setRejecting(false)} disabled={!!action.busy}>{t('common.cancel')}</button>
        <ActionButton busy={action.busy} name="reject" label={t('pending.rejectConfirm')} busyLabel={t('pending.rejecting')} tone="danger" onClick={reject} disabled={!reason.trim()} />
      </> : <>
        <ActionButton busy={action.busy} name="open-reject" label={t('pending.reject')} busyLabel="" onClick={() => setRejecting(true)} />
        <ActionButton busy={action.busy} name="approve" label={t('pending.approve')} busyLabel={t('pending.approving')} tone="primary" onClick={approve} />
      </>}>
      {item.run.input ? <p className="lfq-text"><span className="lfq-k">{t('pending.input')}</span>{item.run.input}</p> : null}
      {outputs.length ? (
        <div className="lfq-outputs"><span className="lfq-k">{t('pending.outputs')}</span>{outputs.map(artifact => <span key={artifact.id} className="lf-badge">{artifact.name}</span>)}</div>
      ) : null}
      {item.draft ? <p className="lfq-hint">{t('pending.assistantAgrees')}</p> : null}
      {rejecting ? (
        <div className="lfq-reject">
          <label className="lfq-k" htmlFor={reasonId}>{t('pending.reason')}</label>
          <textarea id={reasonId} className="lf-input lfq-textarea" value={reason} onChange={event => setReason(event.target.value)} autoFocus rows={3} placeholder={t('pending.reasonPlaceholder')} />
          {upstream.length ? (
            <div className="lfq-target">
              <span className="lfq-k">{t('pending.target')}</span>
              <Select label={t('pending.target')} value={target} onChange={setTarget} options={[{ value: '', label: t('pending.targetDefault') }, ...upstream.map(node => ({ value: node.id, label: node.name }))]} />
            </div>
          ) : null}
        </div>
      ) : null}
    </Card>
  )
}

const relayed = new Set<string>()

/**
 * Sends a continuation the Host still owes, once the receipt it refers to is
 * stored and no turn is running. The Host hands each one out once, so
 * several open pages never send it twice.
 */
export function useContinuationRelay(core: LfCore, sessionId: string, view: ConversationView | undefined, refresh: () => void) {
  const next = view?.generating ? undefined : view?.confirmations?.continuations?.[0]
  const key = next ? `${sessionId}:${next.messageIndex}:${next.draftIndex}` : ''
  useEffect(() => {
    if (!next || relayed.has(key)) return
    relayed.add(key)
    void (async () => {
      try {
        const { continuation } = await claimContinuation(sessionId, next)
        if (continuation) await sendAsPerson(core, sessionId, continuation)
      } catch (error) {
        console.warn('[loopforge] continuation not sent', error)
        relayed.delete(key)
      } finally {
        refresh()
      }
    })()
  }, [key])
}

/** "N 项等你处理 · most urgent · 去处理" above the composer; it never opens the panel by itself. */
export function PendingDock({ items, onOpen }: { items: PendingItem[]; onOpen: () => void }) {
  const { t } = useLf()
  return (
    <div className="lfq-dock" role="status" aria-live="polite">
      <span className="lfq-dock-mark" aria-hidden>⏸</span>
      <strong className="lfq-dock-count">{t('panel.pendingCount', { count: items.length })}</strong>
      <span className="lfq-dock-first">{pendingSummary(items[0], t)}</span>
      <button type="button" className="lfq-dock-go" onClick={onOpen}>{t('pending.go')}<ChevronRight size={12} /></button>
    </div>
  )
}
