# Migration Guide

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../MIGRATION.md)

## v5

Applies to upgrading from v4 to v5.  
This version introduces the workspace directory layout and removes some legacy APIs and downloaders.

### Workspace Directories

The old `tracker/` and `user/` directories under the home directory are no longer read; Serein only reads Tracker and user data under `workspaces/<id>/`.  
Migrate manually before upgrading:

1. Create `workspaces/<id>/` (`<id>` is the workspace directory name, such as `main`)
2. Move the contents of `tracker/` to `workspaces/<id>/tracker/`
3. Move `user/software.json` and `user/lock.json` to `workspaces/<id>/user/`
4. Optionally configure the display name and order in `workspaces/<id>/workspace.toml`
5. Move `user/settings/preferences.json` to `settings/preferences.json`
6. Delete the old `tracker/` and `user/` directories

The workspace ID is the directory name and cannot contain path separators. If no valid workspace exists at startup, `_default` is created automatically.  
Creating Trackers in the UI and the `POST /api/tracker/new` API are removed; create Tracker files manually.

### NDM Downloader Removed

`downloader.method` no longer supports `ndm`. Use `browser`, `aria2`, or `command` instead, for example:

```toml
[downloader]
method = ["aria2", "command"]
```

## v4.2

Applies to upgrading from v4 to v4.2.  
Added `[serein].rule_fetch_concurrency` and `[serein].api_token`.

### Rule Fetch Concurrency

`fetch_concurrency` now only controls update checks. Rule fetching has a separate `rule_fetch_concurrency` option with a default value of 4.  
When omitted, 4 concurrency is used; to adjust it, add it manually:

```toml
[serein]
rule_fetch_concurrency = 4
```

### Local API Token

Added `api_token`, used to verify local API POST requests.  
It is only generated automatically when the configuration is first created; existing configurations are not modified to add it.  
Existing configurations without this field do not verify POST requests; to enable it, add it manually:

```toml
[serein]
api_token = "random-token"
```

## v3

Applies to upgrading from v2 to v3.  
This release refactored downloader configuration and source configuration; the old syntax is no longer compatible.

### Downloader Configuration

It is recommended to back up `config.toml` first, then modify it according to the instructions below.

`download.concurrency` has moved to `[serein].fetch_concurrency`.  
`tracker.platforms` has moved to `[serein].platforms`.  
`access.github_token` has changed to `[access].token.github`.

The old `[download]` section becomes `[downloader]`; see the table below for internal changes:

| Old Configuration | New Configuration |
| --- | --- |
| No `downloader` configured | Keep the default |
| `downloader = ""` | Remove the entry, or change to `method = ["browser"]` |
| `downloader = "browser"` | Change to `method = ["browser"]` |
| `downloader = "aria2c {url}"` (custom command) | Change to `method = ["command"]` and configure `command.args` |

### aria2

Added the `aria2` download method, which can connect to downloaders compatible with aria2 RPC.

```toml
[downloader]
method = ["aria2"]
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
aria2.secret = "..."
```

When `endpoint` is omitted, `http://127.0.0.1:6800/jsonrpc` is used; `secret` is required.

### Downloader Order

`method` uses an array and supports trying methods in order.

```toml
[downloader]
method = ["aria2", "command"]
```

### Source Configuration

Rule sources and dynamic profiles have been merged into `[sources]`:

```toml
# Old configuration
[[rule_sources]]
url = "https://example.com/_source.json"
[profile]
url = "https://example.com/profile.json"

# New configuration
[sources]
rules = ["https://example.com/_source.json"]
profiles = ["https://example.com/profile.json"]
```

The old `user/profile.json` is no longer read. You can delete this file and fetch the configuration again in Serein.

### Developers

Read this section only if you write rule tables or dynamic profiles yourself.

For dynamic profiles, added the `profile_id` field and removed the `version` field.  
When fetching a profile, the program compares the data of the two files to determine whether an update is needed.

The old `serein.rule_source_dev` configuration is changed to the `[sources].source_dev` directory array, with values changed from `_source.json` file paths to directory paths.
