# 迁移说明

[English](docs/en/MIGRATION.md)

## v5

适用于从 v4 升级至 v5。  
本次启用了工作区目录结构，并移除了部分旧接口与下载器。

### 工作区目录

旧的主目录下 `tracker/`、`user/` 不再读取，程序只读取 `workspaces/<id>/` 下的 Tracker 与用户数据。  
升级前需要手动迁移：

1. 新建 `workspaces/<id>/`（`<id>` 为工作区目录名，如 `main`）
2. 将原 `tracker/` 内容移到 `workspaces/<id>/tracker/`
3. 将原 `user/software.json`、`user/lock.json` 移到 `workspaces/<id>/user/`
4. 按需在 `workspaces/<id>/workspace.toml` 中配置展示名与排序
5. 将原 `user/settings/preferences.json` 移到 `settings/preferences.json`
6. 删除旧的 `tracker/`、`user/` 目录

工作区 ID 即目录名，不能包含路径分隔符。程序启动时若不存在有效工作区，会自动创建 `_default`。  
程序内不再提供创建 Tracker 的入口与 `POST /api/tracker/new` 接口，需要手动创建 Tracker 文件。

### 移除 NDM 下载器

`downloader.method` 不再支持 `ndm`。请改用 `browser`、`aria2` 或 `command`，例如：

```toml
[downloader]
method = ["aria2", "command"]
```

## v4.2

适用于从 v4 升级至 v4.2。  
新增 `[serein].rule_fetch_concurrency` 与 `[serein].api_token`。

### 规则拉取并发

`fetch_concurrency` 现在只控制检查更新，规则拉取新增独立配置项 `rule_fetch_concurrency`，默认值为 4。  
未写该项时视为 4 并发，如需调整可手动合入：

```toml
[serein]
rule_fetch_concurrency = 4
```

### 本地 API 令牌

新增 `api_token`，它用于校验本地 API 的 POST 请求。  
仅在首次创建配置时自动生成，已有配置不会自动补充。  
已有配置缺少该项时，不会校验 POST，如需启用，可手动合入：

```toml
[serein]
api_token = "随机令牌"
```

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
method = ["aria2", "command"]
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
