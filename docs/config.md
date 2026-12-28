# 配置

[English](en/config.md)

程序默认将 `~/.vSoft/Serein/` 视为程序的主目录。你可以通过环境变量 `SEREIN_HOME` 覆盖。  
配置文件位于主目录的 `config.toml` 文件。

## 全局配置

Serein 首次启动时，会生成默认配置：

```toml
# Serein 配置
[serein]
host = "127.0.0.1"               # 监听地址，设为 0.0.0.0 则允许局域网访问
port = 12510                     # 监听端口
api_token = ""                   # 本地 API 令牌，首次创建时自动生成；留空则不校验 POST
fetch_concurrency = 16           # 检查更新的并发数
rule_fetch_concurrency = 4       # 规则拉取的并发数
platforms = ["macos", "windows"] # 全局平台偏好，可被 Tracker 中的记录覆盖
# allow_private = false          # 是否允许访问私网与保留地址

[downloader]
# method = ["browser"]            # 下载器数组：browser | aria2 | command，按顺序回退到浏览器
# download_dir = ""              # 下载目录基础路径，留空则跟随下载器
# aria2.endpoint = "http://127.0.0.1:6800/jsonrpc" # JSON-RPC 地址
# aria2.secret = "xxx"            # 密钥
# command.args = ["aria2c", "{url}"] # 第一项为程序路径，{url} 会替换为下载链接，路径可包含空格

[access]
# token.github = "github_xxx"    # GitHub 令牌，用于提升请求限制，对所有发往 api.github.com 的请求生效

# [rule_values]                  # 规则变量，用于填充规则中的自定义变量
# app_id.values = "xxx"

[proxy]
host = ""                        # HTTP 代理，留空则不启用
port = 0

[sources]
# 规则源，默认为 Vanadiry 维护的规则源。你可以添加更多 url
rules = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/_source.json",
]
# 可选：本地开发目录，用于校验数据。若你不是开发者，无须配置此项。
# source_dev = ["~/Project/SereinRulesList"]
# 动态配置，用于热更新前端参数与版本处理行为，可填写多个 url 或本地路径
profiles = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/profile.json",
]
```

### 本地 API 令牌

用于保护本地 API 的 POST 请求，防止其他网页调用。  
首次创建配置时会自动生成一个随机令牌，之后更换可手动修改。  
留空则不校验 POST 请求。已有配置不会自动补写该字段。

### GitHub 令牌

如果你追踪的位于 GitHub Release 的软件比较多，那么建议你配置这个。  
因为 GitHub 对未认证请求限制 60 次/小时，配置 Token 后提升至 5000 次/小时。

访问 [GitHub Personal access tokens](https://github.com/settings/personal-access-tokens)，点击 Generate new token。  
设置名称和你想要的 Expiration 过期时间，其他全部默认即可，然后创建。  
创建后，将 Token 写入到配置文件的 `[access].token.github`，即可提升请求次数上限。

Serein 不会收集你的 Token，请勿将 Token 外泄。

### 规则源

规则源在 `[sources].rules` 中配置，可以填写多个，每条都必须指向一个 `_source.json` 文件，远端或本地皆可，本地路径支持 `~` 展开。  
如果你是规则编写者，请查看 [rules/source](rules/_source.md)。

### 动态配置

`profile.json` 的地址在 `[sources].profiles` 中配置，可以填写多个远端地址或本地路径，本地路径支持 `~` 展开。  
Serein 从远端或本地拉取 `profile.json` 来自动更新前端参数与版本处理行为，例如何种链接被下载器捕获、版本前后缀去除。  
你可以在规则页面右上角拉取动态配置。

### 规则变量

部分规则中，声明了自定义的变量。  
在 `[rule_values]` 中填写之后，Serein 就能自动替换这些内容。  

```toml
[rule_values]
FreeFileSync_Donation_Private.token = "abcdefg"
# 均为 app_id.value_name 这样的键名
AnotherApp.value = "yyy"
```

这项功能允许你持久地储存 Token 等数据，而不必每次更新规则都重新修改。  
若有你未配置的变量，程序会跳过这条检查，并报出提示。

### 代理

如果你的网络无法直接访问上游（规则源、GitHub Release 等），可以为后端配置 HTTP 代理。  
需要同时填写 `host`（IP 或域名）与 `port`，留空 `host` 即不启用代理。例如：

```toml
[proxy]
host = "127.0.0.1"
port = 7890
```

该代理作用于后端的检查更新、拉取规则源与动态配置，以及下载代理（`/api/file`）的上游请求。  
由浏览器或下载器直接发起的下载不受影响。

如果你的代理工具支持 TUN 模式，启动它，将无须单独为 Serein 配置代理。  
（视工具不同，此模式可能叫作：虚拟网卡模式、增强模式、接管所有流量、透明代理等）

### 私网地址放行

程序默认拦截解析到私网或保留地址的出站请求。  
如果你使用校园网、部分 VPN，或有内网私有镜像等，可能会被错误拦截。  
你可以在配置文件的 `[serein]` 段，将 `allow_private` 设置为 `true`。这将禁用程序对解析记录的检查。

```toml
[serein]
allow_private = true
```

## 工作区配置

工作区位于 `workspaces/<id>/`，包含 `workspace.toml`、`tracker/` 与 `user/`。  
其中 `workspace.toml` 支持：

```toml
name = "主要"        # 可选，展示名，默认使用目录名
order = 1            # 排序号，数字小的在前
download_dir = ""    # 可选，工作区下载目录基础路径
```

## 下载路径

下载目录按以下顺序逐层叠加：

1. 全局 `[downloader].download_dir`
2. 工作区 `workspace.toml` 的 `download_dir`
3. Tracker 顶层 `download_dir`，条目级 `download_dir` 覆盖顶层

规则：

- 空值跳过
- 绝对路径（支持 `~` 展开）重置当前 base
- 相对路径拼接到已有的绝对 base；上层没有绝对 base 时忽略
- 支持 POSIX `/...`、Windows 盘符 `C:\...` / `C:/...`、UNC `\\server\share\...`，拼接时按 base 的路径风格处理
- `~` 按运行 Serein 的机器展开，最终目录由下载器所在机器解释
- Serein 不创建目录，也不预校验目录是否存在
- 下载请求缺少或无法解析时，回退到全局目录；全局为空则完全交由下载器

注意：远程访问时不会调用本机下载器，所有下载链接统一由远端浏览器打开。
