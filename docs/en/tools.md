# Tools

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../tools.md)

The `scripts/` directory of the repository provides some helper scripts.

## openvsx-tracker.py

Reads locally installed VSCodium extensions and generates an OpenVSX-type Tracker file.

```bash
python3 scripts/openvsx-tracker.py
```

## clean-software.py

Cleans up apps and platform residue in `user/software.json` that do not belong to any Tracker. By default, it only previews; add `--do` to execute.

```bash
python3 scripts/clean-software.py
python3 scripts/clean-software.py --do
python3 scripts/clean-software.py --home /path/to/serein-home --do
```

`--home` specifies the Serein home directory; the default is `~/.vSoft/Serein`.
