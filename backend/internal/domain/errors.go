package domain

import "errors"

// Error code constants for user-visible errors.
// These are returned to the frontend as error messages,
// and the frontend translates them using i18n keys.
const (
	ErrCommentNotEnabled    = "error.comment.notEnabled"
	ErrPreviewStartFailed   = "error.preview.startFailed"
	ErrCdnNotEnabled        = "error.cdn.notEnabled"
	ErrCdnTokenMissing      = "error.cdn.tokenMissing"
	ErrCdnUploadFailed      = "error.cdn.uploadFailed"
	ErrVercelProjectMissing = "error.deploy.vercelProjectMissing"
	ErrVercelTokenMissing   = "error.deploy.vercelTokenMissing"
	ErrGitTokenMissing      = "error.deploy.gitTokenMissing"
	ErrDeployInProgress     = "error.deploy.inProgress"
	ErrRepoNotConfigured    = "error.deploy.repoNotConfigured"
	ErrNetlifySiteIdMissing = "error.deploy.netlifySiteIdMissing"
	ErrNetlifyTokenMissing  = "error.deploy.netlifyTokenMissing"
	ErrSftpConfigMissing    = "error.deploy.sftpConfigMissing"
	ErrRenderFailed         = "error.render.failed"
	ErrThemeStaleForm       = "error.theme.staleForm"
)

// ErrStaleSettingsForm 设置表单装载后站点或主题已切换，再保存会把旧表单写进当前站点 / 主题，拒绝保存。
var ErrStaleSettingsForm = errors.New(ErrThemeStaleForm)
