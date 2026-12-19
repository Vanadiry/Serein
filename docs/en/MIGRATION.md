# Migration Guide

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../MIGRATION.md)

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
| `downloader = "ndm"` | Change to `method = ["ndm"]` |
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
method = ["aria2", "ndm"]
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
