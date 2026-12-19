# HTML 选择器规则

[English](../en/rules/html_selector.md)

CSS 选择器定位元素，默认取第一个匹配项。

## 示例

规则表：

```toml
[config]
type = "html_selector"
baseurl = "https://example.com"

[config.macos]
url = "https://example.com/download"
v_position = { selector = ".version", regex = "(\\d+(?:\\.\\d+)*)" }
d_position = { selector = ".mac-download", attr = "href" }
```

对应 HTML 片段：

```html
<span class="version">Version 1.2.3</span>
<a class="mac-download" href="/mac/app.dmg">macOS 下载</a>
```

`v_position` 选中 `.version` 文本，正则提取 `1.2.3`。  
`d_position` 选中 `.mac-download` 的 `href`。  
`baseurl` 拼接为 `https://example.com/mac/app.dmg`。

## position 字段

| 写法 | 行为 |
| ---- | ---- |
| `{ selector }` | 取元素文本 |
| `{ selector, attr }` | 取属性值（默认 `href`） |
| `{ selector, regex }` | 取文本后正则捕获组 |

对象可增加 `take` 从全部匹配项中取值，用法见 [规则表](_toml.md#版本取值)。

## 多下载链接

`d_position` 设置 `take = "all"` 时，每个匹配项生成一个下载链接：

```toml
d_position = { selector = "a[href$='-rapt.zip'], a[href$='-renios.zip']", attr = "href", take = "all" }
```
