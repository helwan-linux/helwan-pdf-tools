package main

import "testing"

func TestParsePageSel(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string // selected pages, 1-based
		err  bool
	}{
		{"", 4, "1,2,3,4", false}, {"2", 4, "2", false}, {"1,3-4", 5, "1,3,4", false},
		{"3-", 5, "3,4,5", false}, {"-2", 5, "1,2", false}, {"odd", 5, "1,3,5", false},
		{"even", 5, "2,4", false}, {"9", 5, "", true}, {"x", 5, "", true}, {"4-2", 5, "", true},
	}
	for _, c := range cases {
		sel, err := parsePageSel(c.in, c.n)
		if (err != nil) != c.err {
			t.Fatalf("%q: err=%v", c.in, err)
		}
		if err != nil {
			continue
		}
		var got []int
		for i, ok := range sel {
			if ok {
				got = append(got, i+1)
			}
		}
		if joinPages(got) != c.want {
			t.Fatalf("%q: got %v want %s", c.in, got, c.want)
		}
	}
	if expandNumFmt("صفحة %p من %P", 3, 10, true) != "صفحة ٣ من ١٠" {
		t.Fatal("numfmt")
	}
	if !isLatinText("Page 1 / 3") || isLatinText("صفحة") {
		t.Fatal("latin")
	}
	if c, err := normColor("1a73e8", ""); err != nil || c != "#1A73E8" {
		t.Fatal("color", c, err)
	}
	if _, err := normColor("zzz", ""); err == nil {
		t.Fatal("bad colour accepted")
	}
	if !firstStrongRTL("  1) مرحبا") || firstStrongRTL("Hello مرحبا") {
		t.Fatal("rtl")
	}
}
