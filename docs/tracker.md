# Tracker

[English](en/tracker.md)

Tracker 文件存放在工作区的 `workspaces/<id>/tracker/` 目录下，每个 `.toml` 文件为一个 Tracker，你可以创建多个。

基本格式为：

```toml
display_name = "Tracker Name"  # 可选，仅供前端展示
order = 1                      # 可选，排序（数字小的在前）
type = "app"                   # 可选，Tracker 类型（默认为 app，或 msvsix / openvsx）
download_dir = ""              # 可选，Tracker 默认下载目录

[[tracker]]
app_id = "vanadiry-seshat"
platforms = ["macos"]          # 追踪平台。
download_dir = ""              # 可选，条目级下载目录，覆盖 Tracker 顶层

[[tracker]]
app_id = "vanadiry-serein"
platforms = ["windows", "linux"]
```

Tracker 的 `download_dir` 在全局与工作区目录之后生效，条目级会覆盖 Tracker 顶层而非拼接。  
写法、相对/绝对路径与回退规则见[配置](config.md)和[下载器](downloader.md)。

Tracker 中的 `platforms` 优先级高于配置文件中的 `platforms`。  
当在配置文件中设置了追踪 A 和 B 平台，但 Tracker 中仅设置了 A，则最终只会检查 A 平台的更新。  
不写此字段，将继承 `[serein]` 节中的 `platforms` 设置。

在规则页选中规则源后，可为规则勾选平台：  
点“追踪”把它加入默认 Tracker，或点“复制”复制一段 `[[tracker]]` 片段，自行粘贴到你的 Tracker 文件。  
推荐你根据 Tracker 格式，手动创建和管理。

对于 VSCode 使用的 VSIX 扩展，Serein 内置了一套规则。  
这使得无须规则表即可追踪来自“VS 插件市场”和“OpenVSX”的内容。

如何编写 Tracker，请查看 [rules/vsix](rules/vsix.md)

如果你使用 VSCodium，可以用 [tools](tools.md) 里列出脚本来方便的生成 Tracker。
