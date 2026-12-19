# GitHub Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/github.md)

GitHub rules are a preset JSON rule that reuses the JSON step engine.  
Besides the required TOML fields, only `owner`, `repo`, and `d_position` are needed.

## Config Syntax

Rule table:

```toml
[config]
type = "github"
owner = "Vanadiry"
repo = "Seshat"
per_page = 10 # Defaults to 3 when omitted
allow_prerelease = true # Optional; when true, prereleases are not filtered

[config.macos]
d_position = "darwin-arm64$"

[config.windows]
d_position = "\\.exe$"
```

Corresponding GitHub Release:

```text
seshat-v0.2.5-darwin-arm64
seshat-v0.2.5-windows-amd64.exe
```

Equivalent JSON rule:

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

## Notes

- `v_position` is configured by the program by default and does not need to be declared in the rule. The version always comes from `tag_name`, with the `v` prefix removed automatically
- `d_position` is a regex matching asset filenames
- All matching assets for the same platform are returned
- `url` is not needed; it is built automatically from `owner/repo`
- `per_page` is optional and is appended as `/releases?per_page=N`
- `allow_prerelease` is optional and defaults to `false`. Under this type, Serein filters prereleases by default; setting it to `true` disables filtering

## Value Selection

```toml
[config.macos]
take = "max"
```

See [rule tables](_toml.md#value-selection) for usage.

### For Non-Standard Releases

Sometimes a program publishes something else as a formal Release.  
When extracting releases, Serein does not verify whether the captured content is the "latest release", which may cause extraction errors.

Therefore, you can use a [JSON rule](json.md) to request `https://api.github.com/repos/[owner]/[repo]/releases/latest`.  
This returns the "latest release" recorded by GitHub.
