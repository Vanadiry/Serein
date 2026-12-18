package checker

import "github.com/vanadiry/serein/core/version"

const (
	VersionStatusUpdate  = "update"
	VersionStatusSame    = "same"
	VersionStatusOlder   = "older"
	VersionStatusUnknown = "unknown"
)

// ComputeVersionStatus 计算本地与远端版本的关系
// compare 为 false 时不比较大小，只判断字符串是否不同
func ComputeVersionStatus(current, latest string, compare bool) string {
	if latest == "" {
		return VersionStatusUnknown
	}
	if current == "" {
		return VersionStatusUpdate
	}
	if !compare {
		if current == latest {
			return VersionStatusSame
		}
		return VersionStatusUpdate
	}
	switch version.Compare(latest, current) {
	case 1:
		return VersionStatusUpdate
	case 0:
		return VersionStatusSame
	default:
		return VersionStatusOlder
	}
}
