package handlerutil

import (
	"net/url"
	"slices"
	"testing"
)

func TestQueryList(t *testing.T) {
	q, err := url.ParseQuery("a=1&a=%202%20&a=&b=")
	if err != nil {
		t.Fatal(err)
	}
	if got := QueryList(q, "a"); !slices.Equal(got, []string{"1", "2"}) {
		t.Errorf("a = %q", got)
	}
	if got := QueryList(q, "b"); got != nil {
		t.Errorf("b = %q", got)
	}
}
