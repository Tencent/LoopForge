import type { LfCore } from '../../core/core'
import type { T } from '../../core/locale'
import { NS } from '../../core/locale'
import { LfRoot } from '../../ui/root'
import { SettingsController, SETTINGS_NS } from './controller'
import { SettingsPage } from './SettingsPage'
import { SETTINGS_CSS } from './styles'

/* eslint-disable @typescript-eslint/no-explicit-any */

/** The plugin's configuration page on the Plugins page (`plugins.bundle.config`). */
export function settingsFeature(core: LfCore) {
  core.extraStyles.push({ id: 'settings', css: SETTINGS_CSS })
  return {
    id: 'settings',
    inject: ['slots', 'configForms', 'remote', 'remote.credentials'],
    apply(ctx: any) {
      ctx.effect(() => ctx.configForms.whileServed([SETTINGS_NS], () => {
        const controller = new SettingsController(core, ctx.configForms.get(SETTINGS_NS), ctx.remote)
        const page = ({ t }: { t?: T }) => (
          <LfRoot core={core} t={t} area="settings"><SettingsPage controller={controller} /></LfRoot>
        )
        const offSlot = ctx.slots.inject('plugins.bundle.config', () => ctx.slots.register({
          name: 'plugins.bundle.config',
          key: core.packageName,
          locale: NS,
        }, page))
        return () => {
          if (typeof offSlot === 'function') offSlot()
          controller.dispose()
        }
      }), 'loopforge-dsh.settings')
    },
  }
}
