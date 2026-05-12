package auth

import "testing"

func TestValidateFormat(t *testing.T) {
	cases := []struct {
		in   string
		ok   bool
	}{
		{"ftn_pat_abcdefghijklmnopqrstuvwxyz234567", true},
		{"ftn_pat_2222222222222222222222222222aaaa", true},
		{"ftn_pat_short", false},
		{"ftn_pat_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", false}, // upper-case
		{"ftn_pat_0000000000000000000000000000aaaa", false}, // 0 not in alphabet
		{"random_token", false},
		{"", false},
	}
	for _, c := range cases {
		err := ValidateFormat(c.in)
		if (err == nil) != c.ok {
			t.Errorf("ValidateFormat(%q) ok=%v err=%v", c.in, c.ok, err)
		}
	}
}

func TestRedact(t *testing.T) {
	in := "got 401 for ftn_pat_abcdefghijklmnopqrstuvwxyz234567"
	want := "got 401 for ftn_pat_***"
	if got := Redact(in); got != want {
		t.Errorf("Redact()\nwant %q\ngot  %q", want, got)
	}
}
