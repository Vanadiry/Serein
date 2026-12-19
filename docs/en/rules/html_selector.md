# HTML Selector Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/html_selector.md)

CSS selectors locate elements; the first match is used by default.

## Example

Rule table:

```toml
[config]
type = "html_selector"
baseurl = "https://example.com"

[config.macos]
url = "https://example.com/download"
v_position = { selector = ".version", regex = "(\\d+(?:\\.\\d+)*)" }
d_position = { selector = ".mac-download", attr = "href" }
```

Corresponding HTML snippet:

```html
<span class="version">Version 1.2.3</span>
<a class="mac-download" href="/mac/app.dmg">macOS download</a>
```

`v_position` selects the `.version` text and extracts `1.2.3` with the regex.  
`d_position` selects the `href` of `.mac-download`.  
`baseurl` joins it into `https://example.com/mac/app.dmg`.

## position Fields

| Syntax | Behavior |
| ---- | ---- |
| `{ selector }` | Get element text |
| `{ selector, attr }` | Get attribute value (defaults to `href`) |
| `{ selector, regex }` | Get text, then capture with regex group |

Objects can add `take` to select from all matches; see [rule tables](_toml.md#value-selection).

## Multiple Download Links

When `d_position` sets `take = "all"`, each match generates a download link:

```toml
d_position = { selector = "a[href$='-rapt.zip'], a[href$='-renios.zip']", attr = "href", take = "all" }
```
