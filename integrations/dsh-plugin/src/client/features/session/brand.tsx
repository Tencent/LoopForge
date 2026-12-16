import { logoUrl } from '../../core/api'
import type { Model } from './hooks'

// CLI and model brand marks served by the Host (licenses: assets/logos/README.md).
const ENGINE_LOGO: Record<string, string> = { codebuddy: 'codebuddy', codex: 'codex', 'claude-code': 'claude', opencode: 'opencode', cursor: 'cursor', kimi: 'kimi', dsh: 'deepseek', zcode: 'zhipu', agy: 'gemini' }
const MODEL_BRANDS: [RegExp, string][] = [
  [/^(?:gpt|chatgpt|o[1-9]\d?)(?:$|[-_.\s])/u, 'openai'],
  [/^kimi(?:$|[-_.\s:])|^k\d/u, 'kimi'],
  [/^moonshot/u, 'moonshot'],
  [/^(?:chatglm|glm)(?:$|[-_.\s\d])|^zhipu/u, 'zhipu'],
  [/^hunyuan|^hy\d/u, 'hunyuan'],
  [/^deepseek/u, 'deepseek'],
  [/^(?:qwen|qvq)/u, 'qwen'],
  [/^minimax/u, 'minimax'],
  [/^claude|^anthropic/u, 'claude'],
  [/^gemini|^google/u, 'gemini'],
  [/^grok|^xai/u, 'xai'],
  [/^(?:doubao|seed)/u, 'doubao'],
  [/^(?:composer|auto$)/u, 'cursor'],
]
const MONOGRAM = ['#3b82f6', '#8b5cf6', '#ec4899', '#f97316', '#10b981', '#06b6d4', '#eab308']
const MONO_BRANDS = new Set(['bytedance', 'claude', 'codebuddy', 'codex', 'cursor', 'deepseek', 'moonshot', 'openai', 'opencode', 'xai'])
const DARK_VARIANT: Record<string, string> = { kimi: 'kimi-dark' }

export function modelBrand(model: Pick<Model, 'id' | 'name' | 'family'> | undefined): string {
  if (!model) return ''
  for (const value of [model.id, model.name, model.family]) {
    const key = String(value ?? '').toLowerCase().replace(/^[a-z0-9-]+:/u, '').trim()
    const brand = MODEL_BRANDS.find(([pattern]) => pattern.test(key))
    if (brand) return brand[1]
  }
  return ''
}

export function BrandMark({ name, label, size = 16 }: { name: string; label: string; size?: number }) {
  if (name) {
    const dark = DARK_VARIANT[name]
    if (dark) {
      return (
        <>
          <img className="lf-brand is-light" src={logoUrl(name)} width={size} height={size} alt="" aria-hidden draggable={false} />
          <img className="lf-brand is-dark" src={logoUrl(dark)} width={size} height={size} alt="" aria-hidden draggable={false} />
        </>
      )
    }
    const cls = MONO_BRANDS.has(name) ? 'lf-brand is-mono' : 'lf-brand'
    return <img className={cls} src={logoUrl(name)} width={size} height={size} alt="" aria-hidden draggable={false} />
  }
  const letter = (label.trim()[0] ?? '?').toUpperCase()
  const tint = MONOGRAM[[...label].reduce((sum, char) => sum + char.charCodeAt(0), 0) % MONOGRAM.length]
  return <span className="lf-brand lf-monogram" style={{ width: size, height: size, background: tint, fontSize: Math.round(size * 0.6) }} aria-hidden>{letter}</span>
}

export const engineLogo = (engineId: string) => ENGINE_LOGO[engineId] ?? ''
