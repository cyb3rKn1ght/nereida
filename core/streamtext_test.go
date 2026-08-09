package core

import "testing"

func TestCompleteRuneLen(t *testing.T) {
	// "héllo": h, é (2 bytes: 0xC3 0xA9), l, l, o
	full := []byte("héllo")
	cases := []struct {
		name string
		in   []byte
		want int
	}{
		{"empty", nil, 0},
		{"ascii whole", []byte("abc"), 3},
		{"multibyte whole", full, len(full)},
		{"split mid-rune holds back lead byte", full[:2], 1}, // "h" + lead byte of é
		{"split keeps completed runes", full[:3], 3},         // "h" + full é
		{"lone continuation byte", []byte{0x80}, 1},          // nothing sensible to hold
		{"3-byte rune incomplete", []byte("a\xe2\x82"), 1},   // euro sign missing last byte
		{"3-byte rune complete", []byte("a\xe2\x82\xac"), 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CompleteRuneLen(tc.in); got != tc.want {
				t.Errorf("CompleteRuneLen(%q) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

func TestSplitUTF8(t *testing.T) {
	euro := "€" // 3 bytes: 0xE2 0x82 0xAC
	cases := []struct {
		name     string
		in       string
		limit    int
		wantHead string
		wantTail string
	}{
		{"limit beyond length", "abc", 10, "abc", ""},
		{"ascii exact", "abcdef", 4, "abcd", "ef"},
		{"backs off mid-rune", "ab" + euro + "cd", 3, "ab", euro + "cd"},
		{"keeps whole rune at boundary", "ab" + euro + "cd", 5, "ab" + euro, "cd"},
		{"first rune larger than limit emits whole", euro + "x", 1, euro, "x"},
		{"zero limit keeps nothing", "abc", 0, "", "abc"},
		{"negative limit keeps nothing", "abc", -3, "", "abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			head, tail := SplitUTF8(tc.in, tc.limit)
			if head != tc.wantHead || tail != tc.wantTail {
				t.Errorf("SplitUTF8(%q, %d) = (%q, %q), want (%q, %q)",
					tc.in, tc.limit, head, tail, tc.wantHead, tc.wantTail)
			}
			if head+tail != tc.in {
				t.Errorf("SplitUTF8(%q, %d): head+tail = %q, must reconstruct input",
					tc.in, tc.limit, head+tail)
			}
		})
	}
}
