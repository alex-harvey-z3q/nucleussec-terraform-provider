package provider

import (
	"strconv"
	"strings"
)

func firstString(value map[string]any, keys ...string) string {
	for _, key := range keys {
		if raw, ok := value[key]; ok && raw != nil {
			switch typed := raw.(type) {
			case string:
				return typed
			case float64:
				return strings.TrimSuffix(strings.TrimSuffix(formatFloat(typed), "0"), ".")
			}
		}
	}
	return ""
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func splitTwoPartID(id string) (string, string, bool) {
	parts := strings.SplitN(id, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}
