package reviewerauth

import "testing"

func TestMaskPhone(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "blank", in: "   ", want: ""},
		{name: "egyptian mobile", in: "+201011112222", want: "+20•••••••222"},
		{name: "egyptian mobile 13 characters", in: "+201001122334", want: "+20•••••••334"},
		{name: "local trunk form", in: "0112233444", want: "011••••444"},
		{name: "too short to keep a head and a tail", in: "12345", want: "•••••"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaskPhone(tc.in); got != tc.want {
				t.Errorf("MaskPhone(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
