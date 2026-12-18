package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/vanadiry/serein/core/server"
	"github.com/vanadiry/serein/core/store"
)

func main() {
	home := sereinHome()

	if err := store.Init(home); err != nil {
		fmt.Fprintf(os.Stderr, "Serein: %v\n", err)
		os.Exit(1)
	}

	startServer(home, os.Getenv("SEREIN_SIDECAR") != "1")
}

func sereinHome() string {
	if v := os.Getenv("SEREIN_HOME"); v != "" {
		return v
	}
	dir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Serein: cannot find home dir: %v\n", err)
		os.Exit(1)
	}
	return filepath.Join(dir, ".vSoft", "Serein")
}

func startServer(home string, openBrowser bool) {
	var webFS fs.FS
	if os.Getenv("SEREIN_DEV") == "1" {
		// 开发模式从 web-dist 目录读取前端，避免每次修改都重新编译 Go
		webFS = os.DirFS("web-dist")
	} else {
		sub, err := fs.Sub(webFiles, "web-dist")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Serein: %v\n", err)
			os.Exit(1)
		}
		webFS = sub
	}
	s, err := server.New(home, webFS)
	if err != nil {
		var ve *store.ValidationError
		if errors.As(err, &ve) {
			// SEREIN_ERROR=<标题> 指定错误页标题，其余行作为正文
			fmt.Fprintln(os.Stderr, "SEREIN_ERROR=配置有误")
			for _, e := range ve.Errors {
				fmt.Fprintln(os.Stderr, e)
			}
		} else {
			fmt.Fprintf(os.Stderr, "Serein: %v\n", err)
		}
		os.Exit(1)
	}
	if err := s.Listen(); err != nil {
		fmt.Fprintf(os.Stderr, "Serein: %v\n", err)
		os.Exit(1)
	}
	if openBrowser {
		go server.OpenBrowser("http://" + s.Addr())
	}
	if err := s.Serve(); err != nil {
		fmt.Fprintf(os.Stderr, "Serein: %v\n", err)
		os.Exit(1)
	}
}
