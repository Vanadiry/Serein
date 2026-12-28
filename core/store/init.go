package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vanadiry/serein/core/log"

	"github.com/vanadiry/serein/locales"
)

// 目录与配置文件的权限，config.toml 里有 GitHub token，只需保证仅当前用户可读
// Windows 上权限位不解决问题，代码在那里没有意义
const (
	dirPerm  os.FileMode = 0700
	filePerm os.FileMode = 0600
)

func Init(home string) error {
	dirs := []string{
		home,
		filepath.Join(home, "rules"),
		filepath.Join(home, "profiles"),
		filepath.Join(home, "settings"),
		filepath.Join(home, "workspaces"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, dirPerm); err != nil {
			return fmt.Errorf("%s: %w", locales.Get("store.mkdirFailed", map[string]any{"path": d}), err)
		}
		// 目录已存在时 MkdirAll 不会改权限，补一次
		if err := os.Chmod(d, dirPerm); err != nil {
			return fmt.Errorf("%s: %w", locales.Get("store.chmodFailed", map[string]any{"path": d}), err)
		}
	}

	if err := initConfigFile(home); err != nil {
		return err
	}

	if err := initProfileFile(home); err != nil {
		return err
	}

	if err := log.InitLogger(home); err != nil {
		return err
	}

	if err := ensureDefaultWorkspace(home); err != nil {
		return err
	}

	return nil
}

func initConfigFile(home string) error {
	path := filepath.Join(home, "config.toml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		content, err := defaultConfigWithToken()
		if err != nil {
			return err
		}
		if err := WriteAtomic(path, []byte(content), filePerm); err != nil {
			return err
		}
		return nil
	}
	// 已存在的补一次权限：旧版本创建的是 0644
	return os.Chmod(path, filePerm)
}

// defaultConfigWithToken 在默认配置里填入一个随机 API 令牌
// 只在首次创建配置时调用，已有配置不会补写或修改
func defaultConfigWithToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	return strings.Replace(
		DefaultConfigTOML,
		`api_token = ""`,
		fmt.Sprintf("api_token = %q", token),
		1,
	), nil
}

func initProfileFile(home string) error {
	path := filepath.Join(profileDir(home), DefaultProfileID+".json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return WriteAtomic(path, []byte(DefaultProfileJSON), 0644)
	}
	return nil
}
