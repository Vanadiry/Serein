# 下载器

[English](en/downloader.md)

在 `[downloader]` 节配置 `method` 数组，留空则为默认：

- `browser`（默认）：在浏览器中打开下载链接
- `ndm`：发送到 Neat Download Manager
- `aria2`：发送到 aria2 RPC
- `command`：调用本地命令

数组按顺序尝试，某项运行失败时继续下一项。若全部失败，将始终使用 `browser`（即便没有配置）。

```toml
[downloader]
method = ["aria2", "command"]
# ndm 与 browser 不需要额外配置

# aria2.endpoint 为 JSON-RPC 地址，省略时为 http://127.0.0.1:6800/jsonrpc
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
# aria2.secret 为必填密钥
aria2.secret = "xxx"
# command.args 为参数数组，第一项为程序路径，参数中的 {url} 会替换为下载链接，程序路径可包含空格
command.args = ["aria2c", "{url}"]
```

## Mister Download Manager

Mister Download Manager 提供 aria2 兼容的 JSON-RPC 接口，可以通过 `aria2` 下载方式接入。  
MDM 需要保持运行，才能接收下载任务。

1. 在 MDM 中打开“设置”的“远程”页，点击“aria2 RPC”
2. 勾选“应答 aria2 RPC 调用”
3. 端口保持默认 `6800`，或按需修改
4. 复制界面中的密钥
5. 点击“确定”应用更改
6. 在 Serein 配置中填写界面给出的地址和密钥

```toml
[downloader]
method = ["aria2"]
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
aria2.secret = "密钥"
```
