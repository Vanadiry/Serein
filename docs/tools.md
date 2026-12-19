# 工具

[English](en/tools.md)

仓库的 `scripts/` 目录下提供一些辅助脚本。

## openvsx-tracker.py

读取本机 VSCodium 已安装的扩展，生成一个 OpenVSX 类型的 Tracker 文件。

```bash
python3 scripts/openvsx-tracker.py
```

## clean-software.py

清理 `user/software.json` 中不属于任何 Tracker 的应用与平台残留。默认只预览，加 `--do` 来执行。

```bash
python3 scripts/clean-software.py
python3 scripts/clean-software.py --do
python3 scripts/clean-software.py --home /path/to/serein-home --do
```

`--home` 指定 Serein 主目录，默认 `~/.vSoft/Serein`。
