# 入门

请确保至少读完此处的内容，再继续使用 Serein。

Serein 依赖 Tracker 和规则表来运行。  
Tracker 是一个列表，记录了你需要检查更新的软件 ID。  
程序会根据 ID，在规则中查找，并使用找到的规则，来获取新版本的版本号和下载链接。

默认的规则源 [SereinRulesList](https://github.com/Vanadiry/SereinRulesList) 由 Vanadiry 维护。  
如果你需要新的规则，可以自行创建，或者在默认规则源的仓库中提交 Issue 或 PR。

## 目录

- [配置](config.md)
- [下载器](downloader.md)
- [Tracker](tracker.md)
- [备份](backup.md)
