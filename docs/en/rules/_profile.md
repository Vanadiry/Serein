# Dynamic Profiles

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/_profile.md)

`profile.json` is used to hot-update frontend behavior and backend handling logic without updating Serein itself.  
Serein bundles a set of simple dynamic profiles.

The profile file addresses are specified in `[sources].profiles` of `config.toml`. You can list multiple remote addresses or local paths; local paths support `~` expansion.  
It is recommended to place them in the same repository as the rule source. As long as `profile.json` is not listed in `files` of `_source.json`, it will not be fetched as a rule.

## Format

```json
{
  "profile_id": "official",
  "known_extensions": ["exe", "zip", "dmg"],
  "version_prefixes": ["v", "V", "Version "],
  "version_suffixes": ["\n"]
}
```

### profile_id

A string identifying this dynamic profile. Only letters, numbers, underscores, and hyphens are allowed.  

### known_extensions

An array of strings listing file extensions recognized by the downloader. On page load, the frontend reads this list from the backend and dynamically builds the `DOWNLOAD_EXTS` regular expression to determine whether a download link can be sent directly to the downloader.  
For content that does not match, Serein asks whether to open it in the browser.

### version_prefixes

An array of strings listing prefixes to remove from the beginning of version numbers.  
After each update check, the backend automatically trims prefixes from the extracted remote version string.

Matching rule: match by string length in descending order; longer prefixes take priority.

### version_suffixes

An array of strings listing suffixes to remove from the end of version numbers. Used to clean extra characters (such as newlines and spaces) from extracted version numbers.

## Customization and Distribution

This changes Serein's behavior, so modify it with care.

To customize, simply modify the corresponding file under `SEREIN_HOME/profiles/`.  
To distribute, upload a JSON file with a `profile_id` yourself, then change `[sources].profiles` in `config.toml` to point to it.
