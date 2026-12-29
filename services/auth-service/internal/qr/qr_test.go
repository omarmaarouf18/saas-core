package qr

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"testing"
)

const link = "otpauth://totp/Waddify:sara?secret=ABCDEFGHIJKLMNOPQRSTUVWXYZ234567&"

// TestEncode_MatchesAnotherEncoder compares every module with what the Python
// library qrcode 8 draws for the same text and mask: the shortest and the
// longest text of each version.
func TestEncode_MatchesAnotherEncoder(t *testing.T) {
	for _, tt := range []struct {
		length, version int
		sum             string
	}{
		{14, 1, "f45a4d73c34279a2"},
		{15, 2, "80fbdcb619d20bce"},
		{26, 2, "6f0babb759fa6bed"},
		{27, 3, "3c71f49e9e465928"},
		{42, 3, "2855e283df361375"},
		{43, 4, "df26bd6563b97fb7"},
		{62, 4, "d74bd56472b82dd0"},
		{63, 5, "bc27c2b8c8a01f51"},
		{84, 5, "e1e995ead4b470be"},
		{85, 6, "d3e408b1204bf9b2"},
		{106, 6, "96abd922b36ac9ef"},
		{107, 7, "5dcc06b7cda801a9"},
		{122, 7, "ba099a56b8a6d936"},
		{123, 8, "7152cc0adc6e2605"},
		{152, 8, "4969856f64507280"},
		{153, 9, "bdf5b06d7fcdb545"},
		{180, 9, "0b86ad3c776528fa"},
		{181, 10, "abaf528a47c79c75"},
		{213, 10, "9615e1cd072988fb"},
	} {
		code, err := Encode(strings.Repeat(link, 4)[:tt.length])
		if err != nil {
			t.Fatal(err)
		}
		rows := make([]string, len(code))
		for y, row := range code {
			for _, dark := range row {
				if dark {
					rows[y] += "1"
				} else {
					rows[y] += "0"
				}
			}
		}
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(rows, "\n"))))
		if len(code) != 17+4*tt.version || sum[:16] != tt.sum {
			t.Errorf("%d bytes: %d modules wide, sum %s, want version %d, sum %s", tt.length, len(code), sum[:16], tt.version, tt.sum)
		}
	}
	if _, err := Encode(strings.Repeat("x", 214)); !errors.Is(err, ErrTooLong) {
		t.Errorf("214 bytes: %v", err)
	}
}

func TestPNG(t *testing.T) {
	code, err := Encode(link)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := code.PNG(3)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if side := (len(code) + 8) * 3; img.Bounds().Dx() != side || img.Bounds().Dy() != side {
		t.Errorf("size %v, want %d", img.Bounds(), side)
	}
	for y, row := range code {
		for x, dark := range row {
			if r, _, _, _ := img.At((x+4)*3+1, (y+4)*3+1).RGBA(); (r == 0) != dark {
				t.Fatalf("module %d,%d", x, y)
			}
		}
	}
	if r, _, _, _ := img.At(11, 11).RGBA(); r == 0 {
		t.Error("no quiet zone")
	}
}
