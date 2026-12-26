package handlerutil

import (
	"net/url"
	"strings"
)

// QueryList returns the trimmed, non-empty values of a repeatable query
// parameter, nil when there are none.
func QueryList(q url.Values, key string) []string {
	var out []string
	for _, v := range q[key] {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
