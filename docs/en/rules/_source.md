# Rule Source

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/_source.md)

A rule source is a JSON file always named `_source.json`. It records metadata and how to fetch the rule source.  

## Format

The shape of `files` depends on `type`; the two cannot be mixed.

```jsonc
// type = "rules" (default)
{
  "source_id": "unique rule source identifier",
  "name": "display name (optional)",
  "description": "description (optional)",
  "type": "rules",
  "baseurl": "base path (optional)",
  "files": {
    "app1.toml": "3",
    "app2.toml": "1"
  }
}
```

```jsonc
// type = "list"
{
  "source_id": "unique parent source identifier",
  "type": "list",
  "baseurl": "base path (optional)",
  "files": [
    "001/_source.json",
    "002/_source.json"
  ]
}
```

`name` and `description` are optional and are rendered by the frontend when provided.

When the API fetches rules, the program downloads each `{baseurl}/{files key}` to `rules/{source_id}/` in the Serein home directory.

If the rule source JSON is located somewhere different from the files, you can configure `baseurl` to specify the base directory.  
When omitted, the parent directory of `_source.json` is used automatically.

## Versions

Each file in a `rules`-type source maps to a version string.  
Serein compares it with the locally recorded value; if different, it is considered updated and overwritten with the remote version.  
Version strings can be anything, though arbitrary hashes or incrementing numbers starting from 1 are typically recommended.

You can use the `tool_update_files.py` tool in the [SereinRulesList](https://github.com/Vanadiry/SereinRulesList) repository to conveniently update version strings.  
It traverses all `_source.json` files in the repository, recomputes hashes from file contents, and writes them back.

There is also a `tool_gen_test_list.py` tool that scans all rule tables in the rules repository and generates a test Tracker covering all platforms for convenient checking.

## Recursive Parsing

When `type = "list"`, the source is a parent rule source with nested child rule sources, processed recursively.  
Child rule source JSON files are still named `_source.json`.

```text
├── _source.json
├── 001/
│   ├── _source.json
│   └── app1.toml
└── 002/
    ├── _source.json
    └── app2.toml
```

Notes for recursive parsing:

- The `source_id` of a child rule source must equal its directory name; otherwise the child rule source is ignored and an error is reported.
- `baseurl` is inherited from the parent.
- The `list` source's own `_source.json` is not written to disk.
- The API only shows child rule sources with `type = "rules"` (`001`, `002`), skipping parent sources with `type = "list"`.

## Size Limits

| Limit | Value | Behavior When Exceeded |
| --- | --- | --- |
| Single file | 8 MB | That file fails |
| Files per source | 20000 | The entire source is rejected |
| Download size per source per round | 64 MB | Abandon the source and keep existing local rules |

## ID Conflicts

When multiple rule sources share the same `source_id`, the earlier one in `[sources].rules` order in `config.toml` is used, and the later ones are skipped.
