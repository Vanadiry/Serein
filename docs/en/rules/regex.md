# Regular Expression Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/regex.md)

Regular expressions work on any HTTP response, matching directly against the full response body; suitable for irregularly structured pages.

## Example

Rule table:

```toml
[config]
type = "regex"
baseurl = "https://example.com"

[config.windows]
url = "https://example.com/download"
v_position = "<b>(\\d+(?:\\.\\d+)*)</b>"
d_position = "<a href=\"(/example\\.zip)\""
```

Corresponding HTML snippet:

```html
<b>1.5.3.170</b>
<b>1.5.2</b>
<b>1.4.3</b>
<a href="/example.zip">ZIP</a>
```

## Selecting by Version

`position` can be an object as well as a string; see [rule tables](_toml.md#value-selection) for `take` usage:

```toml
v_position = { regex = "<b>(\\d+(?:\\.\\d+)*)</b>", take = "max" }
```

String syntax is equivalent to `take = "first"`.

## Notes

- The regex must contain one capture group `()`; the value of the first capture group is used
- Multiple matches can be selected with `take`
- For version numbers, `\d+(?:\.\d+)*` is recommended so the number of segments can vary with upstream
