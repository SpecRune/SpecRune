package specrune

import (
	"fmt"
	"os"
	"path/filepath"
)

// UserConfig 是用户级 `~/.specrune/config.yaml` 的解析结果，与仓库内
// `.specrune/config.yaml` 分开读取；个人连接与偏好不随仓库共享。
type UserConfig struct {
	Raw map[string]any
}

// UserConfigPath 返回当前用户的 SpecRune 配置文件路径。
func UserConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("定位用户目录失败: %w", err)
	}
	return filepath.Join(home, ".specrune", FileConfig), nil
}

// LoadUserConfig 读取并解析 `~/.specrune/config.yaml`。
//
// 文件不存在时返回空配置（所有取值走默认），不报错。
func LoadUserConfig() (*UserConfig, error) {
	path, err := UserConfigPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &UserConfig{Raw: map[string]any{}}, nil
		}
		return nil, fmt.Errorf("读取用户配置 %s 失败: %w", path, err)
	}
	tree, err := ParseYAMLSubset(string(raw))
	if err != nil {
		return nil, fmt.Errorf("解析用户配置 %s 失败: %w", path, err)
	}
	return &UserConfig{Raw: tree}, nil
}
