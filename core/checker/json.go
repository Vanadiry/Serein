// JSON 解析器：position 为层级数组，复用通用步进引擎
// 支持单路径、多路径拼接与带 take 的对象形式
package checker

func extractJSONValue(body []byte, pos any, join string) (any, error) {
	root, err := parseJSON(body)
	if err != nil {
		return nil, err
	}
	return stepJSON(root, pos, join)
}

// stepJSON 对已解析的 JSON 树执行步进（供 GitHub checker 复用）
func stepJSON(root any, pos any, join string) (any, error) {
	return resolveStepPosition(root, pos, join, "json")
}
