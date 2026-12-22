import { describe, expect, it, vi } from 'vitest'

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn()
}))

import { allModels, buildModelMappingObject, getModelsByPlatform, getPresetMappingsByPlatform, splitModelMappingObject } from '../useModelWhitelist'

describe('useModelWhitelist', () => {
  it.each(['claude-opus-5-6', 'claude-sonnet-5-6'])('offers %s with the official provider presets', (model) => {
    for (const platform of ['claude', 'anthropic']) {
      expect(getModelsByPlatform(platform)).toContain(model)
      expect(getPresetMappingsByPlatform(platform).find(mapping => mapping.from === model)?.to).toBe(model)
    }
    expect(getPresetMappingsByPlatform('bedrock').find(mapping => mapping.from === model)?.to).toBe(`global.anthropic.${model}`)
  })

  it('offers only the official GPT-6.3 Astra identity', () => {
    const models = getModelsByPlatform('openai')
    expect(models).toContain('gpt-6.3-astra')
    expect(models).not.toContain('gpt-6.3')
    expect(models).not.toContain('gpt-6.3-sol')
    expect(models).not.toContain('gpt-6.3-astra-2026-12-12')
  })

  it('makes Haiku 5.5 selectable without changing existing Haiku models', () => {
    expect(getModelsByPlatform('claude')).toContain('claude-haiku-5-5')
    expect(getModelsByPlatform('anthropic')).toContain('claude-haiku-5-5')
    expect(getModelsByPlatform('claude')).toContain('claude-haiku-4-5-20251001')
    expect(allModels.filter(model => model.value === 'claude-haiku-5-5')).toEqual([
      { value: 'claude-haiku-5-5', label: 'claude-haiku-5-5' }
    ])
  })

  it.each([
    ['claude', 'claude-haiku-5-5'],
    ['anthropic', 'claude-haiku-5-5'],
    ['bedrock', 'anthropic.claude-haiku-5-5']
  ])('saves the official Haiku 5.5 preset for %s accounts', (platform, target) => {
    const preset = getPresetMappingsByPlatform(platform).find(mapping => mapping.from === 'claude-haiku-5-5')
    expect(preset).toBeDefined()
    expect(buildModelMappingObject('mapping', [], preset ? [preset] : [])).toEqual({
      'claude-haiku-5-5': target
    })
  })

  it('makes Sonnet 5.5 selectable in Claude model lists', () => {
    expect(getModelsByPlatform('claude')).toContain('claude-sonnet-5-5')
    expect(getModelsByPlatform('anthropic')).toContain('claude-sonnet-5-5')
    expect(allModels.filter(model => model.value === 'claude-sonnet-5-5')).toEqual([
      { value: 'claude-sonnet-5-5', label: 'claude-sonnet-5-5' }
    ])
  })

  it.each([
    ['claude', 'claude-sonnet-5-5'],
    ['anthropic', 'claude-sonnet-5-5'],
    ['bedrock', 'anthropic.claude-sonnet-5-5']
  ])('saves the official Sonnet 5.5 preset for %s accounts', (platform, target) => {
    const preset = getPresetMappingsByPlatform(platform).find(mapping => mapping.from === 'claude-sonnet-5-5')
    expect(preset).toBeDefined()
    expect(buildModelMappingObject('mapping', [], preset ? [preset] : [])).toEqual({
      'claude-sonnet-5-5': target
    })
  })

  it('openai 模型列表包含 GPT-5.4 官方快照', () => {
    const models = getModelsByPlatform('openai')

    expect(models).toContain('gpt-5.4')
    expect(models).toContain('gpt-5.4-mini')
    expect(models).toContain('gpt-5.4-2026-03-05')
    expect(models).toContain('codex-auto-review')
    expect(models).toContain('gpt-5.6')
  })

  it('openai 模型列表不再暴露已下线的 ChatGPT 登录 Codex 模型', () => {
    const models = getModelsByPlatform('openai')

    expect(models).not.toContain('gpt-5')
    expect(models).not.toContain('gpt-5.1')
    expect(models).not.toContain('gpt-5.1-codex')
    expect(models).not.toContain('gpt-5.1-codex-max')
    expect(models).not.toContain('gpt-5.1-codex-mini')
    expect(models).not.toContain('gpt-5.2-codex')
  })

  it('antigravity 模型列表包含图片模型兼容项', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models).toContain('gemini-2.5-flash-image')
    expect(models).toContain('gemini-3.1-flash-image')
    expect(models).toContain('gemini-3-pro-image')
  })

  it('Claude 模型列表包含新发布的 Claude 模型', () => {
    expect(getModelsByPlatform('claude')).toContain('claude-fable-5-1')
    expect(getModelsByPlatform('claude')).toContain('claude-opus-5-5')
    expect(getModelsByPlatform('antigravity')).toContain('claude-fable-5-1')
    expect(getModelsByPlatform('claude')).toContain('claude-fable-5')
    expect(getModelsByPlatform('antigravity')).toContain('claude-fable-5')
    expect(getModelsByPlatform('claude')).toContain('claude-opus-4-8')
    expect(getModelsByPlatform('antigravity')).toContain('claude-opus-4-8')
  })

  it('xAI 模型列表包含 Grok 4.5 官方模型和别名', () => {
    const models = getModelsByPlatform('grok')

    expect(models).toContain('grok-4.6')
    expect(models).toContain('grok-4.6-latest')
    expect(models).toContain('grok-4.5')
    expect(models).toContain('grok-4.5-latest')
    expect(models).toContain('grok-build-latest')
    expect(models).toContain('grok-imagine-video-1.5-preview')
  })

  it('combined 模式支持 Grok 4.5 官方别名映射', () => {
    const mapping = buildModelMappingObject(
      'combined',
      ['grok-4.5'],
      [
        { from: 'grok-latest', to: 'grok-4.5' },
        { from: 'grok-4.5-latest', to: 'grok-4.5' },
        { from: 'grok-build-latest', to: 'grok-4.5' }
      ]
    )

    expect(mapping).toEqual({
      'grok-4.5': 'grok-4.5',
      'grok-latest': 'grok-4.5',
      'grok-4.5-latest': 'grok-4.5',
      'grok-build-latest': 'grok-4.5'
    })
  })

  it('grok 模型列表包含 Composer 默认项和兼容别名', () => {
    const models = getModelsByPlatform('grok')

    expect(models).toContain('grok-composer-2.5-fast')
    expect(models).not.toContain('grok-composer')
    expect(models).toContain('composer-2.5')
  })

  it('gemini 模型列表包含原生生图模型', () => {
    const models = getModelsByPlatform('gemini')

    expect(models).toContain('gemini-2.5-flash-image')
    expect(models).toContain('gemini-3.1-flash-image')
    expect(models.indexOf('gemini-3.1-flash-image')).toBeLessThan(models.indexOf('gemini-2.0-flash'))
    expect(models.indexOf('gemini-2.5-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash'))
  })

  it('antigravity 模型列表会把新的 Gemini 图片模型排在前面', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models.indexOf('gemini-3.1-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash'))
    expect(models.indexOf('gemini-2.5-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash-lite'))
  })

  it('antigravity 模型列表包含 Gemini 3.1 Pro 通用别名', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models).toContain('gemini-3.1-pro')
  })

  it('whitelist 模式会忽略通配符条目', () => {
    const mapping = buildModelMappingObject('whitelist', ['claude-*', 'gemini-3.1-flash-image'], [])
    expect(mapping).toEqual({
      'gemini-3.1-flash-image': 'gemini-3.1-flash-image'
    })
  })

  it('whitelist 模式会保留 GPT-5.4 官方快照的精确映射', () => {
    const mapping = buildModelMappingObject('whitelist', ['gpt-5.4-2026-03-05'], [])

    expect(mapping).toEqual({
      'gpt-5.4-2026-03-05': 'gpt-5.4-2026-03-05'
    })
  })

  it('whitelist keeps GPT-5.4 mini exact mappings', () => {
    const mapping = buildModelMappingObject('whitelist', ['gpt-5.4-mini'], [])

    expect(mapping).toEqual({
      'gpt-5.4-mini': 'gpt-5.4-mini'
    })
  })

  it('combined 模式会同时保留白名单身份映射和模型映射', () => {
    const mapping = buildModelMappingObject(
      'combined',
      ['gpt-5.4', 'claude-*'],
      [
        { from: 'gpt-latest', to: 'gpt-5.4' },
        { from: 'gpt-5.4', to: 'gpt-5.4-mini' }
      ]
    )

    expect(mapping).toEqual({
      'gpt-5.4': 'gpt-5.4-mini',
      'gpt-latest': 'gpt-5.4'
    })
  })

  it('splitModelMappingObject 会把身份映射还原成白名单，其余保留为映射', () => {
    const parsed = splitModelMappingObject({
      'gpt-5.4': 'gpt-5.4',
      'gpt-latest': 'gpt-5.4',
      ' ': 'gpt-empty',
      broken: 123
    })

    expect(parsed).toEqual({
      allowedModels: ['gpt-5.4'],
      modelMappings: [{ from: 'gpt-latest', to: 'gpt-5.4' }]
    })
  })
})
