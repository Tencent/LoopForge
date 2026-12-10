import { useState } from 'react'
import { request } from '../../core/api'
import { toLfError, type LfError } from '../../core/errors'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronDown, Person, Project } from '../../ui/icons'
import { Popover, Tooltip, usePopover } from '../../ui/overlay'
import { useLf } from '../../ui/root'
import { Listbox } from '../../ui/Select'
import { useComposer, type ComposerState, type Place } from '../session/hooks'

/**
 * The conversation's LoopForge project, above a new conversation and in its
 * header (the execution machine is set on the configuration page and not
 * repeated here). The project can change until LoopForge fixes it; a pick
 * shows at once and rolls back with a reason if LoopForge refuses it.
 */
export function PlaceRow({ sessionId, variant }: { sessionId: string; variant: 'seat' | 'header' }) {
  const { t, core } = useLf()
  const { resource, data } = useComposer(core, sessionId)
  const [error, setError] = useState<LfError>()
  const popover = usePopover()
  if (!data?.configured || !data.place) return null
  const place = data.place
  const projects = data.projects ?? []
  const project = projects.find(entry => entry.id === place.projectId)
  const projectName = place.projectId ? project?.name ?? place.projectId : t('place.project.personal')
  const editable = place.projectEditable && projects.length > 0

  const pick = async (projectId: string) => {
    setError(undefined)
    const previous = data
    resource?.update(current => (current ? { ...current, place: { ...current.place, projectId } } : current))
    try {
      const next = await request<Place>('/composer/project', { body: { session: sessionId, projectId }, op: 'composer.project' })
      resource?.update(current => (current ? { ...current, place: { ...current.place, ...next } } : current))
    } catch (failure) {
      resource?.update(() => previous as ComposerState)
      setError(toLfError(failure, 'composer.project'))
    }
  }

  return (
    <div className={`lfp-place is-${variant}`}>
      {editable ? (
        <button ref={popover.anchor} type="button" className="lfp-place-item is-button" aria-haspopup="listbox" aria-expanded={popover.open && !popover.leaving}
          aria-label={`${t('place.project')}：${projectName}`} onClick={popover.toggle}>
          {place.projectId ? <Project size={variant === 'seat' ? 16 : 14} /> : <Person size={variant === 'seat' ? 16 : 14} />}<span>{projectName}</span><ChevronDown size={variant === 'seat' ? 14 : 12} className="lf-chevron" />
        </button>
      ) : (
        <Tooltip text={place.started ? t('place.project.locked') : undefined}>
          <span className="lfp-place-item is-static" tabIndex={0}>{place.projectId ? <Project size={variant === 'seat' ? 16 : 14} /> : <Person size={variant === 'seat' ? 16 : 14} />}<span>{projectName}</span></span>
        </Tooltip>
      )}
      {place.knowledgeRefs.map(ref => (
        <span key={ref.connectorId} className={`lf-badge${ref.missing ? ' is-warn' : ' is-accent'}`}>{ref.name}</span>
      ))}
      <Popover anchor={popover.anchor} open={popover.open} leaving={popover.leaving} onClose={popover.close} label={t('place.project')} minWidth={240}>
        <Listbox
          label={t('place.project')}
          value={place.projectId}
          searchable={projects.length > 6}
          searchPlaceholder={t('place.project.search')}
          emptyText={t('place.project.none')}
          options={[
            ...(place.started ? [] : [{ value: '', label: t('place.project.personal'), icon: <Person size={14} /> }]),
            ...projects.map(entry => ({ value: entry.id, label: entry.name, icon: <Project size={14} /> })),
          ]}
          onPick={next => {
            popover.close()
            if (next !== place.projectId) void pick(next)
          }}
        />
      </Popover>
      {error ? <span className="lfp-place-error"><ErrorNotice compact error={error} op="composer.project" session={sessionId} /></span> : null}
    </div>
  )
}
