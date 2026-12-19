# JSON Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/json.md)

Requests a URL, parses JSON, and uses hierarchical array stepping to get values.

## Example

Rule table:

```toml
[config]
type = "json"
url = "https://api.example.com/releases/latest"
v_position = [
  [0, "version", "major"],
  [0, "version", "minor"],
  [0, "version", "patch"]
]
v_join = "."

[config.macos]
d_position = [0, "assets", "name~darwin-arm64", "url"]
```

Corresponding JSON:

```json
[
  {
    "version": { "major": 1, "minor": 2, "patch": 3 },
    "assets": [
      { "name": "app-win64.exe", "url": "https://example.com/win64" },
      { "name": "app-darwin-arm64.dmg", "url": "https://example.com/darwin-arm64" }
    ]
  }
]
```

## position Rules

| Value | Current Type | Behavior |
| --- | ------- | ---- |
| String (no `=` / `~`) | Object | Get key |
| String `key=value` | Array | Exact match filter |
| String `key~regex` | Array | Regex filter |
| Integer >= 0 | Array | Index |
| Integer < 0 | Array | Index from the end (-1 = last) |

When multiple matches exist at the end, the first one is used.

### Selecting by Version

position can also be an object, where `path` is the original hierarchy array, and when the final result is an array, select by `take`.  
See [rule tables](_toml.md#value-selection) for `take` usage:

```toml
v_position = { path = ["versions"], take = "max" }
```

### Multi-Path Joining

Passing multiple `position` entries and setting the join separator `v_join` combines multiple strings into one.

In the example at the top of this page, the version number is joined as `1.2.3`.
