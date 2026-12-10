/**
 * Translates error messages from backend.
 * If the error message starts with "error.", it's treated as an i18n key.
 * Otherwise, the raw message is returned as-is.
 */
export function translateError(err: unknown, t: (key: string) => string): string {
  const msg = String(err)
  if (msg.startsWith('error.')) {
    return t(msg)
  }
  return msg
}

/**
 * 保存设置失败时的提示：后端给了错误码（如表单已过期）就显示对应原因，否则显示通用的保存失败。
 */
export function saveErrorMessage(err: unknown, t: (key: string) => string): string {
  const msg = String(err)
  return msg.startsWith('error.') ? t(msg) : t('settings.theme.saveFailed')
}
