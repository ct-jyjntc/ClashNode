package gui

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		left, right string
		want        int
	}{
		{"v0.2.0", "0.1.9", 1},
		{"0.2.0", "v0.2.0", 0},
		{"0.2.1", "0.2.0", 1},
		{"1.0", "1.0.0", 0},
		{"0.9.9", "1.0.0", -1},
	}
	for _, test := range tests {
		got := compareVersions(test.left, test.right)
		if (got > 0) != (test.want > 0) || (got < 0) != (test.want < 0) {
			t.Fatalf("compareVersions(%q, %q) = %d, want sign %d", test.left, test.right, got, test.want)
		}
	}
}
