# 迁移说明

[English](docs/en/MIGRATION.md)

## v3

适用于从 v2 升级至 v3。  
本次重构了下载器配置与源配置，旧写法不再兼容。

### 下载器配置

建议先备份 `config.toml` 配置文件，然后根据下述内容修改。

`download.concurrency` 移至 `[serein].fetch_concurrency`。  
`tracker.platforms` 移至 `[serein].platforms`。  
`access.github_token` 改为 `[access].token.github`。

旧的 `[download]` 段改为 `[downloader]`，其内部变更参考下表：

| 旧配置 | 新配置 |
| --- | --- |
| 未配置 `downloader` | 保持默认 |
| `downloader = ""` | 删除该项，或改为 `method = ["browser"]` |
| `downloader = "browser"` | 改为 `method = ["browser"]` |
| `downloader = "ndm"` | 改为 `method = ["ndm"]` |
| `downloader = "aria2c {url}"`（自定义命令） | 改为 `method = ["command"]` 并配置 `command.args` |

### aria2

新增 `aria2` 下载方式，可对接兼容 aria2 RPC 的下载器。

```toml
[downloader]
method = ["aria2"]
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
aria2.secret = "..."
```

`endpoint` 省略时使用 `http://127.0.0.1:6800/jsonrpc`，`secret` 必填。

### 下载器顺序

`method` 使用数组，支持顺序尝试。

```toml
[downloader]
method = ["aria2", "ndm"]
```

### 源配置

规则源与动态配置合并到 `[sources]`：

```toml
# 旧配置
[[rule_sources]]
url = "https://example.com/_source.json"
[profile]
url = "https://example.com/profile.json"

# 新配置
[sources]
rules = ["https://example.com/_source.json"]
profiles = ["https://example.com/profile.json"]
```

旧的 `user/profile.json` 不再读取，你可以删除这个文件，然后在 Serein 中重新拉取配置。

### 开发者

仅在你自己编写规则表或动态配置，才阅读此段。

对于动态配置，新增 `profile_id` 字段，移除 `version` 字段。  
程序会在拉取配置时，比对两个文件的数据，来判断是否需要更新。

旧配置中的 `serein.rule_source_dev` 改为 `[sources].source_dev` 目录数组，值从 `_source.json` 文件路径改为目录路径。
