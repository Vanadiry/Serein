package checker

import "testing"

func TestParseJSON(t *testing.T) {
	tree, err := parseJSON([]byte(`{"n": 12, "s": "x", "arr": [1, 2]}`))
	if err != nil {
		t.Fatal(err)
	}
	m := tree.(map[string]any)
	if m["n"] != float64(12) {
		t.Fatalf("数字应转为 float64，得到 %T(%v)", m["n"], m["n"])
	}
	if m["s"] != "x" {
		t.Fatalf("s = %v", m["s"])
	}
	if _, ok := m["arr"].([]any); !ok {
		t.Fatalf("arr 应为数组，得到 %T", m["arr"])
	}
}

func TestExtractJSONXMLTake(t *testing.T) {
	body := []byte(`{"versions":["1.2.9","1.2.10","1.2.3"]}`)
	pos := map[string]any{"path": []any{"versions"}, "take": "max"}
	if v, err := extractValue(body, "json", pos, "", ""); err != nil || v != "1.2.10" {
		t.Fatalf("json take max: %v %v", v, err)
	}
	pos["take"] = "min"
	if v, err := extractValue(body, "json", pos, "", ""); err != nil || v != "1.2.3" {
		t.Fatalf("json take min: %v %v", v, err)
	}
	pos["take"] = "first"
	if v, err := extractValue(body, "json", pos, "", ""); err != nil || v != "1.2.9" {
		t.Fatalf("json take first: %v %v", v, err)
	}
	pos["take"] = "all"
	if v, err := extractValue(body, "json", pos, "", ""); err != nil {
		t.Fatalf("json take all: %v", err)
	} else if list, ok := v.([]string); !ok || len(list) != 3 || list[1] != "1.2.10" {
		t.Fatalf("json take all 结果 = %#v", v)
	}
	if v, err := extractValue(body, "json", []any{"versions", 1}, "", ""); err != nil || v != "1.2.10" {
		t.Fatalf("json array path: %v %v", v, err)
	}
	if _, err := extractValue(body, "json", map[string]any{"path": []any{"versions"}, "take": "bad"}, "", ""); err == nil {
		t.Fatal("非法 take 应报错")
	}

	xmlBody := []byte(`<root><v>1.2.9</v><v>1.2.10</v><v>1.2.3</v></root>`)
	xmlPos := map[string]any{"path": []any{"root", "v"}, "take": "max"}
	if v, err := extractValue(xmlBody, "xml", xmlPos, "", ""); err != nil || v != "1.2.10" {
		t.Fatalf("xml take max: %v %v", v, err)
	}
	xmlPos["take"] = "all"
	if v, err := extractValue(xmlBody, "xml", xmlPos, "", ""); err != nil {
		t.Fatalf("xml take all: %v", err)
	} else if list, ok := v.([]string); !ok || len(list) != 3 || list[0] != "1.2.9" || list[2] != "1.2.3" {
		t.Fatalf("xml take all 结果 = %#v", v)
	}
}

func TestParseXML(t *testing.T) {
	tree, err := parseXML([]byte(`<root><version>1.2</version></root>`))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := Step(tree, []any{"root", "version", "#text"}); err != nil || v != "1.2" {
		t.Fatalf("version = %v, %v", v, err)
	}
}
