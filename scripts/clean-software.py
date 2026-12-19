#!/usr/bin/env python3

import argparse
import json
import os
import sys
import tempfile
import tomllib
from pathlib import Path

DEFAULT_HOME = Path.home() / ".vSoft" / "Serein"


def load_tracker_platforms(home: Path) -> dict[str, set[str]]:
    cfg_path = home / "config.toml"
    if not cfg_path.is_file():
        raise SystemExit(f"未找到配置文件：{cfg_path}")
    try:
        cfg = tomllib.loads(cfg_path.read_text(encoding="utf-8"))
    except (OSError, tomllib.TOMLDecodeError) as exc:
        raise SystemExit(f"读取配置失败：{cfg_path}，{exc}")
    default_platforms = cfg.get("serein", {}).get("platforms", [])

    effective: dict[str, set[str]] = {}
    tracker_dir = home / "tracker"
    if not tracker_dir.is_dir():
        raise SystemExit(f"未找到 Tracker 目录：{tracker_dir}")

    for path in sorted(tracker_dir.glob("*.toml")):
        try:
            data = tomllib.loads(path.read_text(encoding="utf-8"))
        except (OSError, tomllib.TOMLDecodeError) as exc:
            print(f"跳过无法解析的 Tracker {path.name}：{exc}", file=sys.stderr)
            continue
        typ = data.get("type") or "app"
        raw = data.get("tracker")
        entries: list[dict] = []
        if isinstance(raw, list):
            entries = [e for e in raw if isinstance(e, dict)]
        elif isinstance(raw, dict) and typ in ("msvsix", "openvsx"):
            ids = raw.get("app_id", [])
            if isinstance(ids, list):
                entries = [
                    {"app_id": app_id, "platforms": [typ]} for app_id in ids if app_id
                ]

        for entry in entries:
            app_id = entry.get("app_id")
            if not app_id:
                continue
            platforms = entry.get("platforms")
            if isinstance(platforms, list) and platforms:
                eff = platforms
            elif typ in ("msvsix", "openvsx"):
                eff = [typ]
            else:
                eff = default_platforms
            effective.setdefault(app_id, set()).update(eff)
    return effective


def clean(
    software: dict, effective: dict[str, set[str]]
) -> tuple[dict, list[str], list[tuple[str, str, object]]]:
    cleaned: dict = {}
    removed_apps: list[str] = []
    removed_platforms: list[tuple[str, str, object]] = []

    for app_id, versions in software.items():
        if app_id not in effective:
            removed_apps.append(app_id)
            continue
        if not isinstance(versions, dict):
            cleaned[app_id] = versions
            continue
        kept = {}
        for key, value in versions.items():
            if key == "_confirmed_at" or key in effective[app_id]:
                kept[key] = value
            else:
                removed_platforms.append((app_id, key, value))
        cleaned[app_id] = kept

    return cleaned, removed_apps, removed_platforms


def write_atomic(path: Path, data: dict) -> None:
    text = json.dumps(data, ensure_ascii=False, indent=4) + "\n"
    mode = path.stat().st_mode & 0o777
    fd, tmp_name = tempfile.mkstemp(
        prefix=path.name + ".", suffix=".tmp", dir=str(path.parent)
    )
    tmp = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            f.write(text)
            f.flush()
            os.fsync(f.fileno())
        os.chmod(tmp, mode)
        os.replace(tmp, path)
    except BaseException:
        tmp.unlink(missing_ok=True)
        raise


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="清理 software.json 中不属于任何 Tracker 的应用与平台残留，默认仅预览",
        epilog="示例：python3 scripts/clean-software.py --home ~/.vSoft/Serein --do",
    )
    parser.add_argument(
        "--home",
        type=Path,
        default=DEFAULT_HOME,
        help="Serein 主目录，默认 ~/.vSoft/Serein",
    )
    parser.add_argument(
        "--do",
        action="store_true",
        help="实际写入清理结果；不加此参数时只预览，不修改文件",
    )
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    home = args.home.expanduser()
    software_path = home / "user" / "software.json"
    if not software_path.is_file():
        print(f"未找到 {software_path}", file=sys.stderr)
        return 1

    try:
        software = json.loads(software_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        print(f"读取 {software_path} 失败：{exc}", file=sys.stderr)
        return 1
    if not isinstance(software, dict):
        print(f"{software_path} 顶层不是对象", file=sys.stderr)
        return 1

    effective = load_tracker_platforms(home)
    cleaned, removed_apps, removed_platforms = clean(software, effective)

    if not removed_apps and not removed_platforms:
        print(f"无需清理：{software_path} 与 Tracker 一致")
        return 0

    print(f"应用条目：{len(software)} 变为 {len(cleaned)}")
    if removed_apps:
        print(f"\n删除不属于任何 Tracker 的应用，共 {len(removed_apps)} 个：")
        for app_id in removed_apps:
            print(f"  - {app_id}")
    if removed_platforms:
        print(f"\n删除不在 Tracker 中的平台字段，共 {len(removed_platforms)} 个：")
        for app_id, key, value in removed_platforms:
            print(f"  - {app_id}.{key} = {value!r}")

    if not args.do:
        print("\n预览：未修改文件")
        return 0

    try:
        write_atomic(software_path, cleaned)
    except OSError as exc:
        print(f"\n写入 {software_path} 失败：{exc}", file=sys.stderr)
        return 1
    print(f"\n已写入 {software_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
