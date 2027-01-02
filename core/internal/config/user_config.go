package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"specrune/internal/disk"
)

// UserConfig 是用户级配置（os.UserConfigDir()/specrune/config.yaml）的解析结果，
// 与仓库内 `.specrune/config.yaml` 分开读取；个人连接与偏好不随仓库共享。
type UserConfig struct {
	Raw map[string]any
}

// userConfigError 是用户级配置读不出来：op 是「读取」或「解析」，path 是文件
// 路径，err 是原因。文件里有 api_key 这类凭据，原因里只留路径、行号与问题，
// 不带任何配置值。
type userConfigError struct {
	op   string
	path string
	err  error
}

func (e *userConfigError) Error() string {
	return fmt.Sprintf("%s用户配置 %s 失败: %v", e.op, e.path, e.err)
}

func (e *userConfigError) Unwrap() error { return e.err }

// UserConfigPath 返回当前用户的 SpecRune 配置文件路径。
func UserConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("定位用户配置目录失败: %w", err)
	}
	return filepath.Join(dir, "specrune", disk.FileConfig), nil
}

// legacyUserConfigPath 是旧版放在家目录里的配置路径，只用于兼容读取。
func legacyUserConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".specrune", disk.FileConfig), nil
}

// LoadUserConfig 读取并解析用户级配置；新位置不存在时回退到旧版
// `~/.specrune/config.yaml`。
//
// 文件不存在时返回空配置（所有取值走默认），不报错。返回的错误对象不含文件里的
// 任何值，调用方可以记录或包装它。
func LoadUserConfig() (*UserConfig, error) {
	path, err := UserConfigPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil && os.IsNotExist(err) {
		if legacy, legacyErr := legacyUserConfigPath(); legacyErr == nil {
			if legacyRaw, legacyReadErr := os.ReadFile(legacy); legacyReadErr == nil {
				path, raw, err = legacy, legacyRaw, nil
			}
		}
	}
	if err != nil {
		if os.IsNotExist(err) {
			return &UserConfig{Raw: map[string]any{}}, nil
		}
		return nil, &userConfigError{op: "读取", path: path, err: err}
	}
	tree, err := ParseYAMLSubset(string(raw))
	if err != nil {
		if syntaxErr, ok := errors.AsType[*yamlSyntaxError](err); ok {
			err = syntaxErr.locationOnly()
		}
		return nil, &userConfigError{op: "解析", path: path, err: err}
	}
	return &UserConfig{Raw: tree}, nil
}
