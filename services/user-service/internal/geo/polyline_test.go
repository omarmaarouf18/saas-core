package geo

import (
	"reflect"
	"testing"
)

func TestDecodePolyline(t *testing.T) {
	// The example of Google's "Encoded Polyline Algorithm Format" page.
	got, err := DecodePolyline("_p~iF~ps|U_ulLnnqC_mqNvxq`@")
	if err != nil {
		t.Fatalf("DecodePolyline: %v", err)
	}
	want := [][2]float64{{38.5, -120.2}, {40.7, -120.95}, {43.252, -126.453}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("points = %v, want %v", got, want)
	}

	if got, err := DecodePolyline(""); err != nil || len(got) != 0 {
		t.Errorf("empty polyline = %v, %v; want no points and no error", got, err)
	}
}

func TestDecodePolyline_Invalid(t *testing.T) {
	for name, encoded := range map[string]string{
		"latitude without longitude": "_p~iF",
		"cut inside a value":         "_p~iF~ps|",
		"character out of range":     "_p~iF ps|U",
		"value that never ends":      "~~~~~~~~~~~~",
		"latitude out of range":      "_sdpP?",
	} {
		if got, err := DecodePolyline(encoded); err == nil {
			t.Errorf("%s: got %v, want an error", name, got)
		}
	}
}

func FuzzDecodePolyline(f *testing.F) {
	f.Add("_p~iF~ps|U_ulLnnqC_mqNvxq`@")
	f.Add("_p~iF")
	f.Fuzz(func(t *testing.T, encoded string) {
		points, err := DecodePolyline(encoded)
		if err != nil {
			return
		}
		for _, p := range points {
			if !validCoordinate(p[0], p[1]) {
				t.Fatalf("invalid point %v from %q", p, encoded)
			}
		}
	})
}
