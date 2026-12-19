# GitHub 规则

[English](../en/rules/github.md)

GitHub 规则是一个预设的 JSON 规则，复用 JSON 步进引擎。  
除了 toml 必须的字段外，仅需要 `owner`、`repo`、`d_position` 即可。

## config 写法

规则表：

```toml
[config]
type = "github"
owner = "Vanadiry"
repo = "Seshat"
per_page = 10 # 不写此项，默认为 3
allow_prerelease = true # 可选，为 true 时不过滤 prerelease

[config.macos]
d_position = "darwin-arm64$"

[config.windows]
d_position = "\\.exe$"
```

对应 GitHub Release：

```text
seshat-v0.2.5-darwin-arm64
seshat-v0.2.5-windows-amd64.exe
```

等效 JSON 规则：

```toml
[config]
type = "json"
url = "https://api.github.com/repos/Vanadiry/Seshat/releases?per_page=10"
v_position = [0, "tag_name"]

[config.macos]
d_position = [0, "assets", "name~darwin-arm64$", "browser_download_url"]

[config.windows]
d_position = [0, "assets", "name~\\.exe$", "browser_download_url"]
```

## 注意事项

- `v_position` 由程序默认配置，无需在规则里声明。版本号始终从 `tag_name` 提取，并自动去 `v` 前缀
- `d_position` 是匹配 asset 文件名的正则
- 同平台匹配多个 asset 时全部返回
- 不需要 `url`，由 `owner/repo` 自动拼接
- `per_page` 可选，拼接为 `/releases?per_page=N`
- `allow_prerelease` 可选，默认 `false`。Serein 在此 type 下默认过滤预发布版，设为 `true` 则不过滤

## 版本取值

```toml
[config.macos]
take = "max"
```

用法见[规则表](_toml.md#版本取值)。

### 对于不标准的 Release

有时，一些程序的 Release 将其他东西作为正式 Release 发布。  
而 Serein 在提取 Release 时，并不会校验捕捉到的内容是否为“最新 Release”，这可能导致提取错误。

因此，可以使用 [JSON 规则](json.md)请求 `https://api.github.com/repos/[owner]/[repo]/releases/latest` API。
这会返回 GitHub 中记录的“最新 Release”。
