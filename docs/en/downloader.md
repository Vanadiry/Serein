# Downloader

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../downloader.md)

Configure the `method` array in the `[downloader]` section; leaving it empty uses the default:

- `browser` (default): open the download link in the browser
- `aria2`: send to aria2 RPC
- `command`: invoke a local command

The array is tried in order; if one item fails, continue to the next. If all fail, `browser` is always used (even if not configured).

```toml
[downloader]
method = ["aria2", "command"]
# browser requires no extra configuration
# download_dir = ""              # Global base download directory; leave empty to follow the downloader

# aria2.endpoint is the JSON-RPC address; defaults to http://127.0.0.1:6800/jsonrpc when omitted
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
# aria2.secret is a required secret
aria2.secret = "xxx"
# command.args is an argument array; first item is the program path
# {url} is replaced with the download link; {dir} is replaced with the resolved download directory (empty when unresolved)
command.args = ["aria2c", "--dir={dir}", "{url}"]
```

## Download Directory

See [Configuration](config.md) and [Tracker](tracker.md) for download directory resolution rules.

- `aria2`: passed through `options.dir`
- `command`: replaces `{dir}` with the final directory
- `browser`: ignored

## Mister Download Manager

Mister Download Manager provides an aria2-compatible JSON-RPC interface and can be used via the `aria2` download method.  
MDM must remain running to receive download tasks.

1. Open the "Remote" page in MDM's "Settings" and click "aria2 RPC"
2. Check "Respond to aria2 RPC calls"
3. Keep the default port `6800`, or change it as needed
4. Copy the secret shown in the interface
5. Click "OK" to apply changes
6. Fill in the address and secret shown in the interface in Serein's configuration

```toml
[downloader]
method = ["aria2"]
aria2.endpoint = "http://127.0.0.1:6800/jsonrpc"
aria2.secret = "secret"
```
