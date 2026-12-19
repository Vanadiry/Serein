# Rule Tables

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/_toml.md)

Each rule table is a `.toml` file. The program recursively loads all content under `rules/`.  

## Structure

```toml
[info]
app_id = "vanadiry-seshat"         # Unique identifier; UUIDs are recommended. When duplicated, the first one read is used
name = "Seshat"                    # Name shown in the frontend
platforms = ["macos", "windows"]   # Platforms
description = "Bangumi Tracker management tool"   # Optional, description
status = ["Maintained", "warn"]         # Optional, status: [message, level]; level may be omitted
official_website = "https://github.com/Vanadiry/Seshat"   # Optional, official website

# Global config shared by this rule table regardless of platform
# Can be overridden by same-named entries in config.os
[config]
type = "json"
url = "https://..."
v_position = "..."

# Per-platform configuration; platforms must be declared in [info].platforms
# Any key declared in config.os replaces the same key in config, even if empty or false
[config.macos]
d_position = "..."
download_method = "downloader"

[config.windows]
d_position = "..."
```

### Status (status)

`status = ["message", "level"]`

Index 0 is always the message.  
Index 1 is optional and is the level. Without a level, an orange dot is shown next to the software name. With a level, the corresponding toast is also shown during update checks.

Allowed levels are `warn`, `error`, and `removed` (case-insensitive). Unknown levels are treated as `warn` and also emit an extra warning.
When the level is `removed`, the program skips this software.

### Rule Variables (rule_values)

In rules, any string value other than "`key`, table name, `app_id`" can use custom variables like `{{name}}`.  
Variable names may contain digits, letters, and underscores, and cannot start with a digit.  
Note that these differ from `{version}` in rules: rule variables are wrapped in double curly braces.

```toml
# This example configures a "Token" custom variable
[config]
type = "json"
url = "https://vanadiry.com/check{{token}}"
```

This feature is typically used for tokens and similar data, but the program does not restrict it; you can define anything.  
Rule table authors should add extra hints for rules containing rule variables.

When configuring, users need to set variable values in the `[rule_values]` section with `app_id.value_name` as the key.  
The program restricts which variables a rule can access based on `app_id` to prevent data leaks.  
If a rule references a variable the user has not configured, the program skips that rule and warns in "Validate Rules".

```toml
[rule_values]
app_id.value_name = "xxx"
```

For user configuration details, see [guide](../guide.md).

### [config]

| Field | Description |
| ---- | ---- |
| `type` | Parser type |
| `url` | Request URL (may be omitted when using pre-requests or platform-specific URLs) |
| `ua` | Custom UA (optional) |
| `headers` | Inline dictionary of custom request headers (optional) |
| `baseurl` | Base for relative paths (only effective when d_position is not direct mode); supports `{pre_request}` or `{pre_request.<id>}` |
| `owner` | `github` only: repository owner |
| `repo` | `github` only: repository name |
| `per_page` | `github` only: number of entries to fetch (optional) |
| `allow_prerelease` | `github` only: allow prereleases without filtering (optional) |
| `take` | `github` only: release selection method, `first / last / max / min`, default `first` (optional) |
| `v_position` | Version number position (format differs per parser; see each parser's documentation) |
| `d_position` | Download link position |
| `v_join` | Separator for joining multiple version number paths |
| `d_join` | Separator for joining multiple download link paths |
| `v_url` | Independent request URL for the version number, overrides `url` (optional) |
| `v_type` | Independent parser type for the version number, overrides `type` (optional) |
| `d_url` | Independent request URL for the download link, overrides `url` (optional) |
| `d_type` | Independent parser type for the download link, overrides `type` (optional) |
| `download_method` | Download method, `browser / downloader`; automatic when omitted (optional) |
| `download_via_proxy` | Force download through the download proxy (optional) |
| `download_name` | Filename written by the download proxy; only with `download_via_proxy` (optional) |
| `compare_versions` | Determine updates by version number comparison (optional, default `true`) |

### Value Selection

`v_position` and `d_position` use the same object syntax as GitHub rules and can use `take` to select data.
This selects a value from multiple matches:

| Value | Behavior |
| --- | --- |
| `first` | First match (default) |
| `last` | Last match |
| `max` / `min` | Maximum / minimum by version number |
| `all` | Return all values |

`max` and `min` compare version numbers:  
numeric segments are compared numerically, missing segments are padded with zero, build metadata is ignored, and prereleases are lower than stable releases.  
For versions in filenames or URLs, the segment containing the most numeric parts is extracted.

`all` is only supported for `d_position`, returning an array of strings; each value becomes a download link.

For `github` rules, `take` is written directly in `[config]` or `[config.<os>]`.  

See each parser's documentation for position syntax.

### Determining Updates

After the remote version is extracted, prefixes and suffixes are removed according to [dynamic profiles](_profile.md), then it is compared with the locally recorded version number.  
When `compare_versions = true` (default), an update is reported only when the remote version is greater than the local version.  
When the remote version is older, no update is reported; it is displayed as older instead.

For dates, hashes, multiple product lines, or other versions unsuitable for numeric comparison, you can disable comparison.  
When disabled, any difference between remote and local version strings counts as an update:

```toml
[config]
compare_versions = false
```

### Download Method and Download Proxy

`download_method` determines how download links are opened. When omitted, the program decides.  
`browser` forces the browser, while `downloader` forces the downloader, ignoring program configuration.  
When using `downloader`, if no downloader is configured or it fails to start, it falls back to `browser`.  

When a download link is not a direct link, contains redirects, and the downloader can handle it, you can set `download_method` to `downloader` to force launching the downloader.

For rules that need to change the filename, enable `download_via_proxy = true`.  
Serein streams upstream data through the download proxy and supports specifying the output filename via `download_name` (if omitted, the upstream filename is used).  
`download_name` supports `{version}` to automatically insert the fetched version.  
(This is not the same feature as [config/proxy](../config.md#proxy))

The built-in `vsix` type uses the download proxy by default without configuration.

### Separate Requests for Version and Download Link

When the version number and download link are on different pages, use `v_url` and `d_url` separately:

```toml
[config]
type = "json"
url = "https://api.example.com/releases/latest"
v_position = ["tag_name"]

# Fetch download link from another page
d_url = "https://example.com/download"
d_type = "html_selector"
d_position = { selector = ".link", attr = "href" }
```

When `v_url` / `d_url` are not set, they fall back to `url`. When `v_type` / `d_type` are not set, they fall back to `type`.

### Pre-Requests

When multi-step redirects are needed, define chained requests with `[pre_request.NNN]`:

```toml
[pre_request.001]
url = "https://example.com/downloads"
type = "html_selector"
position = { selector = ".latest a", attr = "href" }

[pre_request.002]
type = "json"
position = ["data", "download_url"]
```

The URL extracted from the previous step automatically becomes the request URL for the next step. `position` extracts only one link and can use `take` to select by version, but does not support `take = "all"`.

Per-platform support: `[pre_request.001.macos]`, `[pre_request.001.windows]`.

Pre-request results can be used as the base for download link concatenation:

```toml
[config]
baseurl = "{pre_request.001}"
```

`{pre_request.001}` uses the output of the specified step, while `{pre_request}` uses the output of the last step. Referencing a nonexistent step reports an error during validation.

## Format Specification

### Merging Rules

When processing each platform, the program returns data for each platform based on the platform list in `platforms`.  
You can set all config entries for each platform separately in `[config.{os}]`.

Entries in `[config]` are shared by all platforms. Entries in `[config.{os}]` apply only to that platform.  
If the download address and version are identical for every platform, just write everything in `[config]`. (This should be rare)

Therefore, you can assign a different parser type to each platform.

## Tips

When encountering 403 errors or pages requiring human verification, try using `curl`.  
If `curl` can fetch the frontend code, adding `ua = "curl/8.0.0"` to `[config]` will likely bypass it.
