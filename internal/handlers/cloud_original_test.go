package handlers

import "testing"

func TestOriginalRange(t *testing.T) {
	for _, test := range []struct {
		raw        string
		start, end int64
		valid      bool
	}{
		{"", 0, 99, true},
		{"bytes=1-2", 1, 2, true},
		{"bytes=-5", 95, 99, true},
		{"bytes=90-", 90, 99, true},
		{"bytes=98-200", 98, 99, true},
		{"bytes=100-", 0, 0, false},
		{"bytes=1-0", 0, 0, false},
		{"bytes=-0", 0, 0, false},
		{"bytes=1-2,4-5", 0, 0, false},
		{"bytes=--3", 0, 0, false},
	} {
		a, b, ok := originalRange(test.raw, 100)
		if ok != test.valid || ok && (a != test.start || b != test.end) {
			t.Error(test.raw, a, b, ok)
		}
	}
}
