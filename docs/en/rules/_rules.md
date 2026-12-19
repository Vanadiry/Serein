# Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/_rules.md)

## Creating Rule Tables

First, go to the `rules` directory in the Serein home directory and create a `_local` subdirectory.  
Your custom rule tables will be stored there.

Rules support multiple parsing methods and pre-requests.  
First, please read [rules/toml](_toml.md) to learn the rule file format.

Rules support the following parser types; see the corresponding documentation:

- [JSON rules](json.md)
- [XML rules](xml.md)
- [Regular expression rules](regex.md)
- [HTML selector rules](html_selector.md)
- [GitHub rules](github.md)
- [Direct mode](direct.md) (only for `v_type` / `d_type`)

Built-in rules that require no rule table:

- [VSCode VSIX extensions](vsix.md)

## Creating a Rule Source

Creating a rule source makes it easy to organize and distribute rule tables and use them in Serein.

Rule sources are configured via `_source.json` and allow remote or local origins.  
See [rule source](_source.md) to learn the `_source.json` format.

## Dynamic Profiles

Dynamic profiles hot-update some Serein behavior, such as removing version number prefixes and suffixes.

Dynamic profiles are implemented via `profile.json` and allow remote or local origins.  
See [dynamic profiles](_profile.md) to learn the `profile.json` format.  
It is recommended to place them in the same repository as the rule source.

## Local Development Validation

While writing rules and dynamic profiles, you can configure one or more development directories in `config.toml`. Directories may contain `_source.json` and `profile.json`.

```toml
[sources]
source_dev = ["~/Project/SereinRulesList"]
# Multiple entries are allowed; paths support ~ expansion; local directories only
```

After configuring, you can click the "Validate Dev Sources [Dev]" button in the top bar of the Rules page to check whether the rule source and dynamic profile in the directory contain errors.  
This is only a data check; it does not merge with existing rule sources or appear in the rule list.

It checks:

1. Whether files listed in `files` of `_source.json` exist
2. Whether there are extra `.toml` files not listed in `files`
3. Structural and semantic issues in each rule table
4. Whether the JSON format and `profile_id` of `profile.json` are valid
