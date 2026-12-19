//go:build !windows

package locales

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func envLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" || value == "C" || value == "POSIX" {
			continue
		}
		return value
	}
	return ""
}

func systemLocale() string {
	if value := envLocale(); value != "" {
		return value
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLocale").Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}
