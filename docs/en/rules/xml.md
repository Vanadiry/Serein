# XML Rules

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../rules/xml.md)

Converts XML into a tree isomorphic to JSON and uses the same step engine.  
Attributes are stored with a `-` prefix.

## Example

Rule table:

```toml
[config]
type = "xml"
url = "https://example.com/updates.xml"
v_position = [
  ["Version", "Major"],
  ["Version", "Minor"]
]
v_join = "."
d_position = ["channel", "item", "enclosure", "-url~dmg", "-url"]
```

Corresponding XML:

```xml
<updates>
  <Version>
    <Major>26</Major>
    <Minor>4</Minor>
  </Version>
  <channel>
    <item>
      <enclosure url="https://example.com/app.dmg"/>
      <enclosure url="https://example.com/app.exe"/>
    </item>
  </channel>
</updates>
```

Equivalent JSON:

```json
{
  "Version": {
    "Major": { "#text": "26" },
    "Minor": { "#text": "4" }
  },
  "channel": {
    "item": {
      "enclosure": [
        { "-url": "https://example.com/app.dmg" },
        { "-url": "https://example.com/app.exe" }
      ]
    }
  }
}
```

The version number is joined as `"26.4"`; the download link is filtered to dmg via `-type~dmg`.

## position Rules

Same as [JSON](json.md).  
Attributes use a `-` prefix, e.g. `"-url"` gets the `url` attribute.  
Multi-path joining also uses `v_join` / `d_join` to combine multiple paths, following the same rules.

## Notes

- The outermost tag does not need to be included in position; start from the next level.
- When XML has multiple elements with the same name at the same level, they become an array, so an extra step (`~`, `=`, or an index) is needed to enter the target.

See the equivalent JSON for details.
