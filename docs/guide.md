# 入门

[English](en/guide.md)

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

## 基本用法

1. 启动 Serein。
2. 首次使用先前往“规则”页，点击右上角“拉取规则”，来拉取规则表。
3. 在“规则”页搜索需要追踪的软件，点击“追踪”加入当前工作区默认 Tracker。也可手动编辑 `workspaces/<id>/tracker/` 下的文件。
4. 回到“应用”页，选择 Tracker。你可以在顶栏看到检查操作。

实际用法，请你上手试一试，相信你会立刻明白使用方法。  
更多配置与功能说明见上方目录。

## 锁定版本

如果你出于某种目的，希望检查一个软件的版本，却并不想确认。  
可以在应用行，点击“编辑”按钮，并启用“锁定版本”。

锁定后：

- 仍会正常检查更新、展示当前版本、最新版本、下载链接
- 程序将其视为“无更新”，不计入更新数量
- 无法确认版本，仅能手动编辑版本

锁定状态按应用 ID 保存在对应工作区的 `workspaces/<id>/user/lock.json` 中。
