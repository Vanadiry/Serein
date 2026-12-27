# Configuration

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../config.md)

By default, the program uses `~/.vSoft/Serein/` as its home directory. You can override it with the `SEREIN_HOME` environment variable.  
The configuration file is located at `config.toml` in the home directory.

## Global Configuration

On first launch, Serein generates a default configuration:

```toml
# Serein configuration
[serein]
host = "127.0.0.1"               # Listen address; set to 0.0.0.0 to allow LAN access
port = 12510                     # Listen port
api_token = ""                   # Local API token, generated on first creation; empty disables POST verification
fetch_concurrency = 16           # Concurrency for update checks
rule_fetch_concurrency = 4       # Concurrency for rule fetching
platforms = ["macos", "windows"] # Global platform preference; can be overridden by Tracker entries
# allow_private = false          # Whether to allow access to private and reserved addresses

[downloader]
# method = ["browser"]            # Downloader array: browser | aria2 | command; falls back to browser in order
# download_dir = ""              # Base download directory; leave empty to follow the downloader
# aria2.endpoint = "http://127.0.0.1:6800/jsonrpc" # JSON-RPC address
# aria2.secret = "xxx"            # Secret
# command.args = ["aria2c", "{url}"] # First item is the program path; {url} is replaced with the download link; path may contain spaces

[access]
# token.github = "github_xxx"    # GitHub token to raise request limits; applies to all requests to api.github.com

# [rule_values]                  # Rule variables used to fill custom variables in rules
# app_id.values = "xxx"

[proxy]
host = ""                        # HTTP proxy; leave empty to disable
port = 0

[sources]
# Rule sources; defaults to the source maintained by Vanadiry. You can add more URLs
rules = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/_source.json",
]
# Optional: local development directories for data validation. Not needed unless you are a developer.
# source_dev = ["~/Project/SereinRulesList"]
# Dynamic profiles for hot-updating frontend parameters and version handling behavior; can list multiple URLs or local paths
profiles = [
    "https://raw.githubusercontent.com/Vanadiry/SereinRulesList/refs/heads/main/profile.json",
]
```

### Local API Token

Protects local API POST requests from being called by other web pages.  
A random token is generated automatically when the configuration is first created and can be changed manually later.  
An empty token disables POST request verification. Existing configurations are not modified to add this field.

### GitHub Token

If you track many apps hosted on GitHub Releases, configuring this is recommended.  
GitHub limits unauthenticated requests to 60 per hour; configuring a token raises it to 5000 per hour.

Visit [GitHub Personal access tokens](https://github.com/settings/personal-access-tokens) and click Generate new token.  
Set a name and the desired Expiration time; leave everything else at default, then create it.  
After creation, write the token to `[access].token.github` in the configuration file to raise the request limit.

Serein does not collect your token. Do not leak your token.

### Rule Sources

Rule sources are configured in `[sources].rules`. You can list multiple entries, each pointing to a `_source.json` file, either remote or local; local paths support `~` expansion.  
If you are a rule author, see [rules/source](rules/_source.md).

### Dynamic Profiles

The address of `profile.json` is configured in `[sources].profiles`. You can list multiple remote addresses or local paths; local paths support `~` expansion.  
Serein fetches `profile.json` from remote or local sources to automatically update frontend parameters and version handling behavior, such as which links are captured by the downloader and version prefix/suffix removal.  
You can fetch dynamic profiles from the top-right corner of the Rules page.

### Rule Variables

Some rules declare custom variables.  
After filling them in `[rule_values]`, Serein can automatically replace these values.  

```toml
[rule_values]
FreeFileSync_Donation_Private.token = "abcdefg"
# Keys are in the form app_id.value_name
AnotherApp.value = "yyy"
```

This feature lets you persistently store tokens and other data without having to modify them again every time rules are updated.  
If a variable is not configured, the program skips that check and reports a notice.

### Proxy

If your network cannot directly access upstream sources (rule sources, GitHub Releases, etc.), you can configure an HTTP proxy for the backend.  
Both `host` (IP or domain) and `port` must be filled in; leaving `host` empty disables the proxy. For example:

```toml
[proxy]
host = "127.0.0.1"
port = 7890
```

This proxy applies to backend update checks, fetching rule sources and dynamic profiles, and upstream requests for download proxy (`/api/file`).  
Downloads initiated directly by the browser or downloader are not affected.

If your proxy tool supports TUN mode, enabling it means you do not need to configure a proxy separately for Serein.  
(Depending on the tool, this mode may be called virtual network adapter mode, enhanced mode, capture all traffic, transparent proxy, etc.)

### Allowing Private Addresses

By default, the program blocks outbound requests that resolve to private or reserved addresses.  
If you use a campus network, some VPNs, or private internal mirrors, requests may be incorrectly blocked.  
You can set `allow_private` to `true` in the `[serein]` section of the configuration file. This disables the program's check of resolved records.

```toml
[serein]
allow_private = true
```

## Workspace Configuration

Workspaces are stored under `workspaces/<id>/` and contain `workspace.toml`, `tracker/`, and `user/`.  
`workspace.toml` supports:

```toml
name = "Main"        # Optional display name; defaults to the directory name
order = 1            # Sort order; smaller values come first
download_dir = ""    # Optional workspace base download directory
```

## Download Paths

The download directory is resolved layer by layer in this order:

1. Global `[downloader].download_dir`
2. Workspace `workspace.toml` `download_dir`
3. Tracker top-level `download_dir`, with entry-level `download_dir` overriding the top-level value

Rules:

- Empty values are skipped
- An absolute path (with `~` expansion) resets the current base
- A relative path is joined to an existing absolute base; if no absolute base exists, it is ignored
- Supports POSIX `/...`, Windows drive `C:\...` / `C:/...`, and UNC `\\server\share\...`, joining with the base path separator style
- `~` is expanded on the machine running Serein; the final directory is interpreted by the machine running the downloader
- Serein does not create directories or check whether they exist
- If the download request is missing data or cannot be resolved, fall back to the global directory; if the global directory is empty, leave it entirely to the downloader

Note: remote access never invokes the local downloader; all download links are opened by the remote browser.
