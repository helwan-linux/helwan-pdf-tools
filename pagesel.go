package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parsePageSel turns "1,3-5,7-,odd,even,-2" into a per-page selection for a
// document of n pages. An empty string selects every page.
func parsePageSel(s string, n int) ([]bool, error) {
	sel := make([]bool, n)
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "all" {
		for i := range sel {
			sel[i] = true
		}
		return sel, nil
	}
	num := func(t string) (int, error) {
		v, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil || v < 1 {
			return 0, fmt.Errorf("invalid page %q", t)
		}
		if v > n {
			return 0, fmt.Errorf("page %d is out of range (the file has %d pages)", v, n)
		}
		return v, nil
	}
	for _, tok := range strings.Split(s, ",") {
		tok = strings.TrimSpace(tok)
		switch {
		case tok == "":
			continue
		case tok == "odd" || tok == "even":
			for i := 1; i <= n; i++ {
				if (tok == "odd") == (i%2 == 1) {
					sel[i-1] = true
				}
			}
		case strings.Contains(tok, "-"):
			parts := strings.SplitN(tok, "-", 2)
			a, b := 1, n
			var err error
			if strings.TrimSpace(parts[0]) != "" {
				if a, err = num(parts[0]); err != nil {
					return nil, err
				}
			}
			if strings.TrimSpace(parts[1]) != "" {
				if b, err = num(parts[1]); err != nil {
					return nil, err
				}
			}
			if a > b {
				return nil, fmt.Errorf("invalid range %q", tok)
			}
			for i := a; i <= b; i++ {
				sel[i-1] = true
			}
		default:
			v, err := num(tok)
			if err != nil {
				return nil, err
			}
			sel[v-1] = true
		}
	}
	return sel, nil
}

// joinPages formats 1-based page numbers as "1,2,3".
func joinPages(p []int) string {
	parts := make([]string, len(p))
	for i, v := range p {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}
