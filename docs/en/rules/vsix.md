# VSIX Extension Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/vsix.md)

Serein has built-in support for checking VSCode extension updates; no rule table is needed.

## Supported Marketplaces

- **VS Marketplace**: Visual Studio Marketplace (`type: "msvsix"`)
- **OpenVSX**: Open VSX Registry (`type: "openvsx"`)

Both are used in exactly the same way; only the download source differs.  
Generally, msvsix is suitable for VSCode users, while openvsx is suitable for open-source builds such as VSCodium.

## Tracker

Simply create a Tracker list like the following; no platform is needed.

```toml
display_name = "Name"
type = "msvsix"

[tracker]
app_id = [
    "ms-python.python",
    "ms-vscode.cpptools",
]
```

Tracker's `type` (Tracker type) is the marketplace code you want to connect to: `msvsix` or `openvsx`.

`app_id` is the extension ID.  
In the extensions page of VSCode or similar software, right-click an extension and choose "Copy ID".  
Alternatively, check the "Identifier" section in the right sidebar of the extension details page.  
Extension IDs have the format `publisher.extension`.
