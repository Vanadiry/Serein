# 迁移说明

## v2.4

适用于从 2.3.x 升级至 2.4.x。  
2.4.0 重构了下载器配置，旧的下载器字符串写法不再兼容。

### 下载器配置

建议先备份配置文件，然后根据下述内容修改 `[download]` 段。

| 旧配置 | 新配置 |
| --- | --- |
| 未配置 `downloader` | 保持默认 |
| `downloader = ""` | 删除该项，或改为 `downloader = ["browser"]` |
| `downloader = "browser"` | 改为 `downloader = ["browser"]` |
| `downloader = "ndm"` | 改为 `downloader = ["ndm"]` |
| `downloader = "aria2c {url}"`（自定义命令） | 改为 `downloader = ["command"]` 并配置 `[download.command].args` |

### aria2

新增 `aria2` 下载方式，可对接兼容 aria2 RPC 的下载器。

```toml
[download]
downloader = ["aria2"]

[download.aria2]
endpoint = "http://127.0.0.1:6800/jsonrpc"
secret = "..."
```

`endpoint` 省略时使用 `http://127.0.0.1:6800/jsonrpc`，`secret` 必填。

### 下载器顺序

`downloader` 现在改为数组，支持顺序尝试。

```toml
[download]
downloader = ["aria2", "ndm"]
```
