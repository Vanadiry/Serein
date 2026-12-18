// XML 解析器，position 为层级数组，- 前缀取属性
// 与 JSON 共用同一套步进引擎，支持单路径、多路径拼接与带 take 的对象形式
package checker

func extractXMLValue(body []byte, pos any, join string) (any, error) {
	root, err := parseXML(body)
	if err != nil {
		return nil, err
	}
	return resolveStepPosition(root, pos, join, "xml")
}
