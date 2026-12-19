package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/log"
)

const lockFile = "lock.json"

// LoadLockedApps 读取被锁定版本的应用 ID 集合
// 文件不存在视为没有锁定；文件损坏时留档并返回空集合，避免影响 Tracker 列表
func LoadLockedApps(home string) (map[string]bool, error) {
	path := filepath.Join(home, "user", lockFile)
	locked := make(map[string]bool)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return locked, nil
		}
		return locked, fmt.Errorf("read lock data: %w", err)
	}
	if len(data) == 0 {
		return locked, nil
	}

	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		backup, qerr := quarantineUserData(path)
		if qerr != nil {
			msg := fmt.Sprintf("锁定数据无法解析，且无法留档：%v", err)
			log.LogfError("[user] %s", msg)
			events.EmitSticky("error", "[user]", msg)
			return locked, fmt.Errorf("lock.json 不合法，且无法留档：%w；留档失败：%v", err, qerr)
		}
		msg := fmt.Sprintf("锁定数据无法解析，已留档为 %s，原文件可从该路径取回", backup)
		log.LogfError("[user] %s", msg)
		events.EmitSticky("error", "[user]", msg)
		return locked, fmt.Errorf("lock.json 不合法，已留档为 %s：%w", backup, err)
	}
	for _, id := range ids {
		if id != "" {
			locked[id] = true
		}
	}
	return locked, nil
}

// SaveLockedApps 写入锁定应用集合，去重并按字典序稳定输出，使用临时文件原子替换
func SaveLockedApps(home string, locked map[string]bool) error {
	ids := make([]string, 0, len(locked))
	for id := range locked {
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	data, err := json.MarshalIndent(ids, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Join(home, "user")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".lock-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, filepath.Join(dir, lockFile))
}
