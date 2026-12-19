# Tracker

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../tracker.md)

Tracker files are stored in the `tracker` directory of the home directory. Each `.toml` file is one Tracker, and you can create multiple files.

The basic format is:

```toml
display_name = "Tracker Name"  # Optional, for frontend display only
order = 1                      # Optional, sort order (smaller numbers first)
type = "app"                   # Optional, Tracker type (defaults to app, or msvsix / openvsx)

[[tracker]]
app_id = "vanadiry-seshat"
platforms = ["macos"]          # Platforms to track.

[[tracker]]
app_id = "vanadiry-serein"
platforms = ["windows", "linux"]
```

`platforms` in a Tracker takes precedence over `platforms` in the configuration file.  
If the configuration file tracks platforms A and B, but the Tracker only specifies A, only platform A updates will be checked.  
If this field is omitted, it inherits the `platforms` setting in the `[serein]` section.

After selecting a rule source on the Rules page, you can check platforms for a rule:  
Click "Track" to add it to the default Tracker, or click "Copy" to copy a `[[tracker]]` snippet and paste it into your Tracker file yourself.  
You are encouraged to create and manage Tracker files manually following the Tracker format.

For VSIX extensions used by VSCode, Serein has built-in rules.  
This allows tracking content from the "VS Marketplace" and "OpenVSX" without a rule table.

To learn how to write Trackers, see [rules/vsix](rules/vsix.md).

If you use VSCodium, you can use the scripts listed in [tools](tools.md) to easily generate a Tracker.
