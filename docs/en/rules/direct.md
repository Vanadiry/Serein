# Direct Mode

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/direct.md)

Direct mode can only be configured in `v_type` and/or `d_type`. It cannot be used as the main `type`.

Use it when the version number or download link follows a fixed pattern and does not require requesting a page to parse.  
The program returns the string directly as the result and does not send HTTP requests for the direct-configured part.

## Direct Download Link

When `d_type = "direct"`, `d_url` is used directly as the download link.  
If the download link needs to include the current version number, you can use `{version}` to substitute the extracted version number.

```toml
[config]
type = "json"
url = "https://api.example.com/releases/latest"
v_position = ["tag_name"]

d_type = "direct"
d_url = "https://cdn.example.com/releases/{version}/app.dmg"
```

`d_url` can also contain command text (values without a protocol are treated as commands).  
For such entries, clicking the download button copies the command to the clipboard. Serein does not execute the command.

```toml
d_type = "direct"
d_url = "git clone --mirror git@github.com:owner/repo.git"
```

## Direct Version Number

When `v_type = "direct"`, `v_url` is used directly as the version number.  
Note that version numbers in direct mode are still processed by the rules in [dynamic profiles](_profile.md).

```toml
[config]
type = "json"
v_type = "direct"
v_url = "1.2.3"

d_type = "direct"
d_url = "https://cdn.example.com/app-{version}.zip"
```

Direct version numbers are generally not recommended.  
With a direct version number, check results do not change with actual releases, and the Serein frontend cannot display updates well.
