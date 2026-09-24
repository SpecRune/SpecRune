package platform

import "crypto/rand"
import "encoding/hex"

// randomToken 生成 32 字节的十六进制随机令牌。
func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// RandomHex 生成 n 字节的随机十六进制串，供会话标识等场景使用。
func RandomHex(n int) (string, error) {
	if n <= 0 {
		n = 8
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
