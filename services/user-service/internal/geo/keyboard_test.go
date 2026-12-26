package geo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestAutocompleteQueries(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		// Arabic typed on the English layout: the Arabic text goes first.
		{"hgjpvdv", []string{"التحرير", "hgjpvdv"}},
		{"[hlum hglkw,vm", []string{"جامعة المنصورة", "[hlum hglkw,vm"}},
		{"ahvu hg[li,vdm", []string{"شارع الجمهورية", "ahvu hg[li,vdm"}},
		{"Ahvu 15", []string{"شارع 15", "Ahvu 15"}},
		{"'k'h", []string{"طنطا", "'k'h"}},
		// Real Latin text stays first.
		{"Cairo Festival City", []string{"Cairo Festival City", "ؤشهقخ بثسفهرشم ؤهفغ"}},
		{"HSBC", []string{"HSBC", "اسلاؤ"}},
		{"15 May St.", []string{"15 May St.", "15 ةشغ سفز"}},
		{"Mansoura, Egypt", []string{"Mansoura, Egypt", "ةشىسخعقشو ثلغحف"}},
		// English typed on the Arabic layout.
		{"ؤشهقخ", []string{"ؤشهقخ", "cairo"}},
		{"ةشىسخعقش", []string{"ةشىسخعقش", "mansoura"}},
		// Nothing to convert.
		{"12345", []string{"12345"}},
		{"شارع Nasr", []string{"شارع Nasr"}},
	} {
		if got := autocompleteQueries(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("autocompleteQueries(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAutocompleteAnyLayout_RequestsAndFallback(t *testing.T) {
	var asked []string
	known := map[string]string{"التحرير": "ميدان التحرير", "Cairo": "Cairo", "cairo": "Cairo"}
	failFrom := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, body.Input)
		if failFrom > 0 && len(asked) >= failFrom {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		resp := map[string]any{}
		if name := known[body.Input]; name != "" {
			resp["suggestions"] = []map[string]any{{"placePrediction": map[string]any{
				"placeId": "p", "text": map[string]any{"text": name},
			}}}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()
	c := NewClient(Config{APIKey: "k", PlacesBaseURL: srv.URL})

	for _, tc := range []struct {
		name, query, want string
		failFrom          int
		asked             []string
		err               error
	}{
		{name: "mistyped Arabic takes one request", query: "hgjpvdv", want: "ميدان التحرير", asked: []string{"التحرير"}},
		{name: "real English takes one request", query: "Cairo", want: "Cairo", asked: []string{"Cairo"}},
		{name: "mistyped English after an empty answer", query: "ؤشهقخ", want: "Cairo", asked: []string{"ؤشهقخ", "cairo"}},
		{name: "nothing either way stops at two", query: "zzaq", asked: []string{"zzaq", "ئئشض"}},
		{name: "second request failing is an empty answer", query: "zzaq", failFrom: 2, asked: []string{"zzaq", "ئئشض"}},
		{name: "first request failing is an error", query: "zzaq", failFrom: 1, asked: []string{"zzaq"}, err: ErrRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked, failFrom = nil, tc.failFrom
			got, err := c.AutocompleteAnyLayout(context.Background(), tc.query, "s", "ar")
			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if !reflect.DeepEqual(asked, tc.asked) {
				t.Errorf("asked Google for %q, want %q", asked, tc.asked)
			}
			if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0].Primary != tc.want) {
				t.Errorf("suggestions = %+v, want %q", got, tc.want)
			}
		})
	}
}
