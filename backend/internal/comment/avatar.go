package comment

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
)

// gravatarURL 邮箱对应的 Cravatar（兼容 Gravatar）头像地址；邮箱为空返回空。
// d=404：没注册过头像的邮箱返回 404 而不是灰色剪影，前端加载失败时换成生成头像。
func gravatarURL(email string) string {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return ""
	}
	hash := md5.Sum([]byte(email))
	return fmt.Sprintf("https://cravatar.cn/avatar/%s?d=404", hex.EncodeToString(hash[:]))
}
