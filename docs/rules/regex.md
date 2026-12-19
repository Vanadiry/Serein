# 正则表达式规则

[English](../en/rules/regex.md)

正则适用于任何 HTTP 响应，会直接对响应全文做正则匹配，适合结构不规则的页面。

## 示例

规则表：

```toml
[config]
type = "regex"
baseurl = "https://example.com"

[config.windows]
url = "https://example.com/download"
v_position = "<b>(\\d+(?:\\.\\d+)*)</b>"
d_position = "<a href=\"(/example\\.zip)\""
```

对应 HTML 片段：

```html
<b>1.5.3.170</b>
<b>1.5.2</b>
<b>1.4.3</b>
<a href="/example.zip">ZIP</a>
```

## 按版本选值

`position` 除字符串外，还可写成对象，`take` 用法见 [规则表](_toml.md#版本取值)：

```toml
v_position = { regex = "<b>(\\d+(?:\\.\\d+)*)</b>", take = "max" }
```

字符串写法等价于 `take = "first"`。

## 注意事项

- 正则必须包含一个捕获组 `()`，取第一个捕获组的值
- 多个符合的结果可通过 `take` 选择
- 版本号推荐用 `\d+(?:\.\d+)*`，段数随上游变化
