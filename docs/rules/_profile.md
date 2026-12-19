# 动态配置

[English](../en/rules/_profile.md)

`profile.json` 用于在不更新 Serein 自身的情况下，热更新前端行为和后端处理逻辑。  
Serein 内置了一组简单的动态配置。

配置文件的地址在 `config.toml` 的 `[sources].profiles` 中指定，可以填写多个远端地址或本地路径，本地路径支持 `~` 展开。  
推荐和规则源放在同一个仓库中，只要不将 `profile.json` 列入 `_source.json` 的 `files` 列表，它就不会被作为规则拉取。

## 格式

```json
{
  "profile_id": "official",
  "known_extensions": ["exe", "zip", "dmg"],
  "version_prefixes": ["v", "V", "Version "],
  "version_suffixes": ["\n"]
}
```

### profile_id

字符串，标识这个动态配置文件，仅允许字母、数字、下划线和连字符。  

### known_extensions

字符串数组，列出可被下载器识别的文件扩展名。页面加载时前端从后端读取此列表，动态构造 `DOWNLOAD_EXTS` 正则用于判断下载链接是否可直接发送到下载器。
对于未能匹配到的内容，Serein 会询问是否在浏览器中打开。

### version_prefixes

字符串数组，列出需要从版本号开头去除的前缀。  
后端在每次检查更新后，自动对提取到的远端版本号字符串执行前缀裁剪。

匹配规则：按字符串长度降序匹配，较长的前缀优先。

### version_suffixes

字符串数组，列出需要从版本号末尾去除的后缀。用于清理提取到的版本号中的多余字符（如换行符、空格）。

## 自定义和分发

这会改变 Serein 的行为，因此请谨慎修改。

若要自定义，只需要修改 `SEREIN_HOME/profiles/` 下对应文件即可。  
若要分发，你需要自行上传带 `profile_id` 的 JSON 文件，然后修改 `config.toml` 的 `[sources].profiles` 指向它。
