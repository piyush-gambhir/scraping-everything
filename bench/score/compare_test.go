package main

import "testing"

func TestCompare(t *testing.T) {
	a := &seen{
		Blocks: []string{"Fresh bread, every day!", "Rye 4.20 €", "12:41:07", "ok", "Call us before noon on any day of the week and we keep one for you"},
		Links:  []string{"https://www.a.example/menu/?x=1", "https://a.example/today"},
	}
	b := &seen{Blocks: []string{"Fresh bread, every day!", "Rye 4.20 €", "12:41:55", a.Blocks[4]}, Links: a.Links[:1]}
	w := want(a, b)
	if len(w.blocks) != 3 || len(w.links) != 1 || len(w.prices) != 1 {
		t.Fatalf("wanted %+v", w)
	}
	all := w.in("FRESH BREAD\nevery day\nRye € 4.20\nCall us (+44 1) before noon on any day of the week and we keep one for you", []string{"http://a.example/menu"})
	if all.Links != 1 || all.Prices != 1 || all.Text != 1 {
		t.Errorf("got %+v", all)
	}
	if none := w.in("Please wait", nil); none.Text != 0 || none.Links != 0 || none.Prices != 0 {
		t.Errorf("got %+v", none)
	}
	if e := extra("Fresh bread, every day!\nWe use cookies", a, b); e != 0.5 {
		t.Errorf("extra %v", e)
	}
	if empty := want(&seen{}, &seen{}).in("x", nil); empty.Text != -1 {
		t.Errorf("got %+v", empty)
	}
}

func TestVerdict(t *testing.T) {
	full := &reference{Blocks: 100, Status: 200}
	for name, tc := range map[string]struct {
		s    site
		r    read
		want string
	}{
		"complete":             {site{Kind: "shop", Reference: full}, read{Outcome: "ok", Found: &found{Text: 0.95}}, "good"},
		"partial":              {site{Kind: "shop", Reference: full}, read{Outcome: "ok", Found: &found{Text: 0.3}}, "false success"},
		"failed":               {site{Kind: "shop", Reference: full}, read{Outcome: "empty_page"}, "false failure"},
		"refused":              {site{Kind: "shop"}, read{Outcome: "blocked"}, "failure"},
		"gone and said so":     {site{Kind: "gone", Reference: full}, read{Outcome: "http_error"}, "good"},
		"gone and not noticed": {site{Kind: "gone", Reference: full}, read{Outcome: "ok", Found: &found{Text: 1}}, "false success"},
	} {
		if got := verdict(&tc.s, &tc.r); got != tc.want {
			t.Errorf("%s: got %s", name, got)
		}
	}
}
