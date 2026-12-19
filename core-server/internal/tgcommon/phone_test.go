package tgcommon

import "testing"

func TestGetDCByPhone(t *testing.T) {
	cases := []struct {
		phone string
		dc    int
	}{
		{"+12106286157", 1},
		{"12106286157", 1},
		{"+8613800138000", 5},
		{"+447895875754", 4},
		{"+8801712345678", 5},
		{"+97433123456", 4},
		{"+38344123456", 2},
		{"+252612345678", 4},
		{"+971501234567", 4},
		{"+97336123456", 4},
		{"+999999", 0},
	}
	for _, tc := range cases {
		if got := GetDCByPhone(tc.phone); got != tc.dc {
			t.Errorf("GetDCByPhone(%q) = %d, want %d", tc.phone, got, tc.dc)
		}
	}
	if len(DCMapping) != 203 {
		t.Fatalf("DCMapping entries = %d, want 203", len(DCMapping))
	}
}
