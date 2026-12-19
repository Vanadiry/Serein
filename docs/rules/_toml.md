# 规则表

[English](../en/rules/_toml.md)

每个规则表，为一个 `.toml` 文件，程序递归加载 `rules/` 下所有内容。  

## 结构

```toml
[info]
app_id = "vanadiry-seshat"         # 唯一标识，更推荐直接用 UUID。重复时自动取先读到的
name = "Seshat"                    # 名称，会在前端显示
platforms = ["macos", "windows"]   # 平台
description = "番组计划 Tracker 管理工具"   # 可选，描述
status = ["维护中", "warn"]         # 可选，状态：[消息, 等级]，等级可省略
official_website = "https://github.com/Vanadiry/Seshat"   # 可选，官网

# 全局 config，在当前规则表中通用，不论平台
# 允许被 config.os 中同名配置覆盖
[config]
type = "json"
url = "https://..."
v_position = "..."

# 允许在此处为每个平台做特定配置，平台必须在 [info] 中的 platforms 声明
# 只要在 config.os 中声明的配置，都会替换 config 中的同名项，即使字段值为空或 false
[config.macos]
d_position = "..."
download_method = "downloader"

[config.windows]
d_position = "..."
```

### 状态（status）

`status = ["消息", "等级"]`

下标 0 恒为消息。  
下标 1 可选，为等级。若无等级，则会在软件名旁边展示橙色圆点。若有等级，检查更新时还会额外弹出对应等级的 toast。

等级允许 `warn`、`error`、`removed`（大小写不敏感）。未知等级按 `warn` 处理，并额外告警。
等级为 `removed` 时，程序将跳过这个软件。

### 规则变量（rule_values）

规则中，除了“`key`、表名、`app_id`”以外，其他的任何字符串值都可以设置 `{{name}}` 这样的自定义变量。  
自定义变量名允许由数字、字母、下划线组成，不能以数字开头。  
需要注意的是，需要与规则中的 `{version}` 区分：规则变量以双花括号包裹。

```toml
# 这个示例中，配置了“Token”自定义变量
[config]
type = "json"
url = "https://vanadiry.com/check{{token}}"
```

通常情况下，这个功能被用作填写 Token 等数据，但程序并未对此限制，可以随意定义。  
规则表的编写者应当对含有规则变量的规则，做出额外提示。

用户配置时，需要在 `[rule_values]` 段，以 `app_id.value_name` 作为键名，配置变量值。  
程序将根据 `app_id` 来限制规则能够访问的变量，以防止数据泄露。  
规则引用了、但用户未配置的变量，程序会跳过该规则，并在“校验规则”中告警。

```toml
[rule_values]
app_id.value_name = "xxx"
```

关于用户配置，详见 [guide](../guide.md)。

### [config]

| 字段 | 说明 |
| ---- | ---- |
| `type` | 解析器类型 |
| `url` | 请求地址（前置请求或各平台有 URL 时可省略） |
| `ua` | 自定义 UA（可选） |
| `headers` | 自定义请求头内联字典（可选） |
| `baseurl` | 拼接相对路径（仅 d_position 非直通模式时生效），可使用 `{pre_request}` 或 `{pre_request.<id>}` |
| `owner` | 仅 `github`：仓库作者 |
| `repo` | 仅 `github`：仓库名 |
| `per_page` | 仅 `github`：拉取条数（可选） |
| `allow_prerelease` | 仅 `github`：允许不过滤 prerelease（可选） |
| `take` | 仅 `github`：release 选择方式，`first / last / max / min`，默认 `first`（可选） |
| `v_position` | 版本号定位（各解析器格式不同，详见各解析器文档） |
| `d_position` | 下载链接定位 |
| `v_join` | 版本号多路径拼接分隔符 |
| `d_join` | 下载链接多路径拼接分隔符 |
| `v_url` | 版本号独立请求地址，覆盖 `url`（可选） |
| `v_type` | 版本号独立解析器类型，覆盖 `type`（可选） |
| `d_url` | 下载链接独立请求地址，覆盖 `url`（可选） |
| `d_type` | 下载链接独立解析器类型，覆盖 `type`（可选） |
| `download_method` | 下载方式，`browser / downloader`，不写则自动（可选） |
| `download_via_proxy` | 强制通过下载代理（可选） |
| `download_name` | 下载代理落盘文件名，仅 `download_via_proxy`（可选） |
| `compare_versions` | 按版本号大小判定更新（可选，默认 `true`） |

### 版本取值

`v_position` 与 `d_position` 的对象写法和 GitHub 规则，可以使用 `take` 指定数据。
这用于从多个匹配结果中取值：

| 值 | 行为 |
| --- | --- |
| `first` | 第一个（默认） |
| `last` | 最后一个 |
| `max` / `min` | 按版本号取最大 / 最小 |
| `all` | 返回全部值 |

`max` 与 `min` 按版本号比较：  
数字段按数值比较，缺段补零，忽略构建元数据，预发布版本低于正式版。
文件名或 URL 中的版本会提取数字段最多的片段。

`all` 仅支持 `d_position`，返回字符串数组，每个值都会成为下载链接。

`github` 规则的 `take` 直接写在 `[config]` 或 `[config.<os>]` 中。  

各解析器的 position 写法见对应解析器文档。

### 判定更新

远端版本提取后，会先按[动态配置](_profile.md)去除前后缀，再与本地记录的版本号比较。  
`compare_versions = true`（默认）时，只有远端版本大于本地版本才判定为更新。  
远端版本更旧时不会提示更新，而是显示为更旧。

对于日期、哈希或多产品线等不适合按数字大小比较的版本，可以关闭比较。  
关闭后，只要远端与本地版本字符串不同即判定为更新：

```toml
[config]
compare_versions = false
```

### 下载方式和下载代理

`download_method` 决定下载链接的打开方式。不写此项，将交由程序决定。  
`browser` 将强制使用浏览器，`downloader` 会强制使用下载器，而无视程序配置。  
当使用 `downloader` 时，若下载器没有配置或者启动失败，会回退到 `browser`。  

当下载链接是非直链的、含重定向的，且下载器能够处理时，可以配置 `download_method` 为 `downloader`，以强制拉起下载器。

对于一些需要修改文件名的规则，可以开启 `download_via_proxy = true`。  
Serein 会经下载代理，流式转发上游数据，并支持通过 `download_name` 来指定落盘文件名（若不写此项，则会沿用上游文件名）。  
`download_name` 中支持使用 `{version}` 来自动填入获取到的版本。  
（这与 [config/proxy](../config.md#代理) 不是同一个功能）

对于内置的 `vsix` 类型，会默认通过下载代理，无须配置。

### 分开请求版本号与下载链接

当版本号和下载链接位于不同页面时，使用 `v_url` 和 `d_url` 分别指定：

```toml
[config]
type = "json"
url = "https://api.example.com/releases/latest"
v_position = ["tag_name"]

# 下载链接从另一个页面获取
d_url = "https://example.com/download"
d_type = "html_selector"
d_position = { selector = ".link", attr = "href" }
```

未设置 `v_url` / `d_url` 时，回退到 `url`。未设置 `v_type` / `d_type` 时，回退到 `type`。

### 前置请求

当需要多步跳转时，用 `[pre_request.NNN]` 定义链式请求：

```toml
[pre_request.001]
url = "https://example.com/downloads"
type = "html_selector"
position = { selector = ".latest a", attr = "href" }

[pre_request.002]
type = "json"
position = ["data", "download_url"]
```

上一步提取的 URL 自动成为下一步的请求地址。`position` 只提取一个链接，可使用 `take` 按版本选值，但不支持 `take = "all"`。

支持分平台：`[pre_request.001.macos]`、`[pre_request.001.windows]`。

前置请求的结果可以作为下载链接拼接基址：

```toml
[config]
baseurl = "{pre_request.001}"
```

`{pre_request.001}` 使用指定步骤的输出，`{pre_request}` 使用最后一步的输出。引用不存在的步骤会在校验时报错。

## 格式规范

### 合并规则

程序处理每个平台时，会根据 `platforms` 记录的平台列表，返回每个平台的数据。  
你可以在 `[config.{os}]` 中，分别设置每个平台的所有 config。

在 `[config]` 中记录的内容，是所有平台共用的内容。`[config.{os}]` 记录的是单独这个平台使用的内容。  
若每个平台的下载地址、版本都一模一样，全部写到 `[config]` 中即可。（这种情况应该很少吧）

因此，你可以给每个平台都设置不同的解析器类型。

## 提示

当遇到 403 错误以及需要人机验证的页面，可以尝试使用 `curl`。  
如果 `curl` 能够获取到前端代码，则在 `[config]` 中加入：`ua = "curl/8.0.0"` 大概率可以绕过。
