package stats

import (
	"math"
	"regexp"
	"strconv"
	"testing"
)

func month(income int64, groups ...Group) Month {
	m := Month{Income: income, Groups: groups}
	for _, g := range groups {
		m.Spent += g.Spent
	}
	return m
}

func group(id string, cats ...Category) Group {
	g := Group{ID: id, Name: id, Categories: cats}
	for _, c := range cats {
		if c.Spent > 0 {
			g.Spent += c.Spent
		}
	}
	return g
}

func cat(id string, spent int64) Category { return Category{ID: id, Name: id, Spent: spent} }

func nodes(s Sankey) map[string]Node {
	out := map[string]Node{}
	for _, n := range s.Nodes {
		out[n.ID] = n
	}
	return out
}

func column(s Sankey, c int) []string {
	var ids []string
	for _, n := range s.Nodes {
		if n.Column == c {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

var pathNumbers = regexp.MustCompile(`-?\d+(\.\d+)?`)

// checkGeometry: nodes in a column don't overlap, and every flow leaves and enters
// within its nodes' edges.
func checkGeometry(t *testing.T, s Sankey) {
	t.Helper()
	byID := nodes(s)
	for c := 0; c < 3; c++ {
		ids := column(s, c)
		for i := 1; i < len(ids); i++ {
			prev, n := byID[ids[i-1]], byID[ids[i]]
			if n.Y < prev.Y+prev.H {
				t.Errorf("%s overlaps %s", n.ID, prev.ID)
			}
		}
	}
	for _, l := range s.Links {
		var p []float64
		for _, f := range pathNumbers.FindAllString(l.Path, -1) {
			v, _ := strconv.ParseFloat(f, 64)
			p = append(p, v)
		}
		// M x0 y0 C ... x1 y1 L x1 y1+w C ... x0 y0+w Z
		y0, y1, y1w, y0w := p[1], p[7], p[9], p[15]
		from, to := byID[l.From], byID[l.To]
		if y0 < from.Y-0.1 || y0w > from.Y+from.H+0.1 || y1 < to.Y-0.1 || y1w > to.Y+to.H+0.1 {
			t.Errorf("flow %s -> %s outside its nodes: %v", l.From, l.To, p)
		}
	}
}

func TestLayoutWithSavings(t *testing.T) {
	s := Layout(month(100000, group("food", cat("groceries", 40000), cat("eating out", 20000), cat("refunded", -5000)), group("home", cat("rent", 30000))))
	if got := column(s, 0); len(got) != 1 || got[0] != "income" {
		t.Fatalf("column 0: %v", got)
	}
	if got := column(s, 1); len(got) != 3 || got[0] != "group:food" || got[1] != "group:home" || got[2] != "saved" {
		t.Fatalf("column 1: %v", got)
	}
	if got := column(s, 2); len(got) != 3 || got[2] != "category:rent" {
		t.Fatalf("column 2 (the refunded category left out): %v", got)
	}
	n := nodes(s)
	if n["saved"].Amount != 10000 || n["group:food"].Amount != 60000 {
		t.Fatalf("saved %d, food %d", n["saved"].Amount, n["group:food"].Amount)
	}
	if r := n["group:food"].H / n["group:home"].H; math.Abs(r-2) > 0.01 {
		t.Errorf("heights not proportional: food/home = %.3f", r)
	}
	if math.Abs(n["income"].H-(n["group:food"].H+n["group:home"].H+n["saved"].H)) > 0.01 {
		t.Error("income isn't as tall as what it flows into")
	}
	if len(s.Links) != 6 {
		t.Errorf("links: %d, want income to 3 and groups to 3 categories", len(s.Links))
	}
	checkGeometry(t, s)
}

func TestLayoutSpendingAboveIncome(t *testing.T) {
	s := Layout(month(50000, group("food", cat("groceries", 60000)), group("home", cat("rent", 30000))))
	if got := column(s, 0); len(got) != 2 || got[1] != "from-savings" || nodes(s)["from-savings"].Amount != 40000 {
		t.Fatalf("column 0: %v", got)
	}
	if got := column(s, 1); len(got) != 2 {
		t.Fatalf("no Saved when spending beats income: %v", got)
	}
	into := map[string]int64{}
	for _, l := range s.Links {
		into[l.To] += l.Amount
	}
	if into["group:food"] != 60000 || into["group:home"] != 30000 {
		t.Fatalf("groups don't get their spending from income and savings: %v", into)
	}
	checkGeometry(t, s)

	only := Layout(month(0, group("food", cat("groceries", 1000))))
	if got := column(only, 0); len(got) != 1 || got[0] != "from-savings" {
		t.Fatalf("no income: column 0 is %v", got)
	}
}

func TestLayoutEdges(t *testing.T) {
	if s := Layout(Month{}); s.Height != 0 || len(s.Nodes) != 0 {
		t.Fatalf("empty month: %+v", s)
	}
	s := Layout(month(1000000, group("food", cat("big", 900000), cat("tiny", 1))))
	if n := nodes(s)["category:tiny"]; n.H != minNode {
		t.Errorf("tiny category height %.2f, want the minimum %.0f", n.H, minNode)
	}
	if n := nodes(s)["saved"]; n.H < minGroup {
		t.Errorf("saved too short for its label: %.2f", n.H)
	}
	checkGeometry(t, s)
}
