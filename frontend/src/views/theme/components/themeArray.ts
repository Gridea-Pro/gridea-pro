import type { IThemeConfigArrayField, IThemeConfigItemOption } from '@/interfaces/theme'

export type ThemeRow = Record<string, unknown>

export function newThemeRow(fields: IThemeConfigArrayField[]): ThemeRow {
  return Object.fromEntries(fields.map((field) => {
    const empty = field.type === 'toggle' || field.type === 'switch' ? false : ''
    return [field.name, field.value === undefined ? empty : JSON.parse(JSON.stringify(field.value))]
  }))
}

// 旧的下拉框会把数值和布尔值保存成字符串。优先精确匹配，仅在必要时兼容旧值。
export function optionIndex(options: IThemeConfigItemOption[], value: unknown): string {
  const exact = options.findIndex((option) => option.value === value)
  const index = exact >= 0 ? exact : options.findIndex((option) => String(option.value) === value)
  return index < 0 ? '' : String(index)
}
