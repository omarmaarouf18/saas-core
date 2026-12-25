package geo

import "errors"

var errInvalidPolyline = errors.New("invalid encoded polyline")

// DecodePolyline decodes Google's encoded polyline format (precision 5) into
// [latitude, longitude] pairs.
func DecodePolyline(encoded string) ([][2]float64, error) {
	points := make([][2]float64, 0, len(encoded)/4)
	var lat, lng int64
	for i := 0; i < len(encoded); {
		for _, coord := range []*int64{&lat, &lng} {
			delta, next, err := decodePolylineValue(encoded, i)
			if err != nil {
				return nil, err
			}
			*coord += delta
			i = next
		}
		p := [2]float64{float64(lat) / 1e5, float64(lng) / 1e5}
		if !validCoordinate(p[0], p[1]) {
			return nil, errInvalidPolyline
		}
		points = append(points, p)
	}
	return points, nil
}

// decodePolylineValue reads one signed value starting at i and returns it with
// the index after it. A coordinate delta fits in six 5-bit chunks.
func decodePolylineValue(encoded string, i int) (int64, int, error) {
	var result int64
	for shift := 0; shift < 35; shift += 5 {
		if i >= len(encoded) || encoded[i] < 63 || encoded[i] > 126 {
			return 0, 0, errInvalidPolyline
		}
		chunk := int64(encoded[i] - 63)
		i++
		result |= (chunk & 0x1f) << shift
		if chunk < 0x20 {
			if result&1 != 0 {
				return ^(result >> 1), i, nil
			}
			return result >> 1, i, nil
		}
	}
	return 0, 0, errInvalidPolyline
}
