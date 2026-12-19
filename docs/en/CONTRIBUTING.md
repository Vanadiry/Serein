# Contributing

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../CONTRIBUTING.md)

## Feature Development

We currently do not accept PRs for major features. If you have a request, please open an Issue first.

## Rule Contributions

The built-in rule source repository is located at [Vanadiry/SereinRulesList](https://github.com/Vanadiry/SereinRulesList).  
To contribute rules or fix errors, please go to the repository above.

## Integrating with Serein

[docs/api/openapi.yaml](/docs/api/openapi.yaml) is intended for developers integrating with Serein.

## Building

GitHub Release packages are built by GitHub Actions.  
Local builds require `go`, `rust`, `pnpm`, and `uv`.

```bash
pnpm install
uv run scripts/build.py server/desktop/sdev/dev
```
