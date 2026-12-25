package handlerutil

import (
	"math"
	"net/http/httptest"
	"testing"
)

func TestParsePaginationParams(t *testing.T) {
	const maxPage = math.MaxInt64 / 100
	tests := []struct {
		query        string
		page         int64
		limit        int64
		clampedLimit int64
	}{
		{"", 1, 20, 20},
		{"?page=3&limit=50", 3, 50, 50},
		{"?page=2", 2, 20, 20},
		{"?limit=1", 1, 1, 1},
		{"?limit=100", 1, 100, 100},
		{"?limit=101", 1, 20, 100},
		{"?page=0&limit=0", 1, 20, 20},
		{"?page=-5&limit=-1", 1, 20, 20},
		{"?page=abc&limit=xyz", 1, 20, 20},
		{"?page=1.5&limit=%2010", 1, 20, 20},
		{"?page=&limit=", 1, 20, 20},
		{"?page=9223372036854775807&limit=100", maxPage, 100, 100},
		{"?page=9223372036854775808&limit=9223372036854775808", 1, 20, 20},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/admin/things"+tt.query, nil)
			if page, limit := ParsePaginationParams(r, 20, 100); page != tt.page || limit != tt.limit {
				t.Errorf("ParsePaginationParams = (%d, %d), want (%d, %d)", page, limit, tt.page, tt.limit)
			}
			page, limit := ParsePaginationParamsClamped(r, 20, 100)
			if page != tt.page || limit != tt.clampedLimit {
				t.Errorf("ParsePaginationParamsClamped = (%d, %d), want (%d, %d)", page, limit, tt.page, tt.clampedLimit)
			}
			if page*limit < 0 {
				t.Errorf("page*limit overflowed: %d*%d", page, limit)
			}
		})
	}
}
