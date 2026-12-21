package mask_test

import (
	"testing"

	"jmsproxy/internal/mask"
)

// TestCredentials 表驱动覆盖多种 URL 与错误串的脱敏。
func TestCredentials(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			"长值保留首尾",
			"https://host/members/getsub.php?service=ABCD1234EFGH&id=12345678",
			"https://host/members/getsub.php?service=ABCD***EFGH&id=1234***5678",
		},
		{"短值整体替换", "?service=abc&id=12345678", "?service=***&id=1234***5678"},
		{"xid 参数", "error: xid=abcdefghij", "error: xid=abcd***ghij"},
		{"空白分隔", "service=ABCDEFGHIJ id=abcdefg", "service=ABCD***GHIJ id=***"},
		{"非凭证参数不动", "?foo=bar&service=ABCDEFGH", "?foo=bar&service=ABCD***EFGH"},
		{"恰好八位", "id=12345678", "id=1234***5678"},
		{"空值", "id=", "id=***"},
		{"无参数原样", "plain error message", "plain error message"},
		{"大写键名", "&SERVICE=ABCDEFGHIJKL", "&SERVICE=ABCD***IJKL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mask.Credentials(tc.in); got != tc.want {
				t.Fatalf("Credentials(%q) = %q, 期望 %q", tc.in, got, tc.want)
			}
		})
	}
}
