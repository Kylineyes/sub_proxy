// Package mask 对日志与错误信息中的凭证做脱敏。
package mask

import "regexp"

// keep 是首尾各保留的字符数。
const keep = 4

// credentialPattern 匹配查询参数中的 service/id/xid，并保留其分隔前缀。
// 支持 ?service=xxx、&id=yyy 以及空白分隔的键值对形式。
var credentialPattern = regexp.MustCompile(`(?i)(^|[?&;\s])(service|id|xid)=([^&\s]*)`)

// Credentials 将查询参数中的凭证值替换为首尾各 4 位、中间为 *** 的形式。
// 值长度不足 8 时整体替换为 ***。
func Credentials(text string) string {
	return credentialPattern.ReplaceAllStringFunc(text, func(match string) string {
		sub := credentialPattern.FindStringSubmatch(match)
		if len(sub) != 4 {
			return match
		}
		return sub[1] + sub[2] + "=" + maskValue(sub[3])
	})
}

// maskValue 按长度脱敏单个凭证值。
func maskValue(value string) string {
	if len(value) < 2*keep {
		return "***"
	}
	return value[:keep] + "***" + value[len(value)-keep:]
}
