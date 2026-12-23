package stats

import (
	"fmt"
	"math"
)

// Kind is what a Sankey node is; the page picks its colour from it.
type Kind int

const (
	KindIncome Kind = iota
	KindEarlier
	KindGroup
	KindSaved
	KindCategory
)

// Node is a rectangle in a column: 0 Income and From earlier months, 1 groups and
// Saved, 2 categories, savings categories and Left over. Color is the group's
// position, shared by its categories and flows. Parent is the column 1 node a
// column 2 node takes its money from.
type Node struct {
	ID         string
	Name       string
	Amount     int64
	Column     int
	Kind       Kind
	Color      int
	Parent     string
	X, Y, W, H float64
}

// Link is a band from one node to the next column; Path fills it.
type Link struct {
	From, To         string
	FromName, ToName string
	Amount           int64
	Kind             Kind // the target's
	Color            int
	Path             string
}

type Sankey struct {
	Width, Height float64
	Nodes         []Node
	Links         []Link
}

const (
	sankeyWidth = 1000.0
	nodeWidth   = 12.0
	spanHeight  = 480.0 // the amounts of the fullest column span this many units
	minNode     = 10.0  // so tiny categories stay visible
	minGroup    = 36.0  // room for a two-line label, in columns 0 and 1
	nodeGap     = 10.0  // with minNode, one line of 15-unit text per category
	margin      = 10.0
)

// columnX are the left edges of the three columns' nodes, leaving room for labels
// left of column 0 and right of column 2.
var columnX = [3]float64{170, 470, 770}

// Layout places a month as Income -> group -> category, and Saved -> savings category
// and Left over. Only positive flows are drawn. Spending and savings above income come
// from a From earlier months node, and income above spending flows to Saved, so the
// first two columns always add up. A month with nothing to draw has a zero Height.
func Layout(m Month) Sankey {
	var s Sankey
	income := max(m.Income, 0)
	var spent, moved int64
	for _, g := range m.Groups {
		spent += g.Spent
	}
	for _, c := range m.Savings {
		moved += max(c.Spent, 0)
	}
	total := max(income, spent+moved)
	if total == 0 {
		return s
	}
	k := spanHeight / float64(total)

	var columns [3][]Node
	if income > 0 {
		columns[0] = append(columns[0], Node{ID: "income", Name: "Income", Amount: income, Kind: KindIncome})
	}
	if spent+moved > income {
		columns[0] = append(columns[0], Node{ID: "earlier", Name: "From earlier months", Amount: spent + moved - income, Kind: KindEarlier})
	}
	// A group's colour is its position in m.Groups, so the page's table matches.
	for color, g := range m.Groups {
		if g.Spent <= 0 {
			continue
		}
		columns[1] = append(columns[1], Node{ID: "group:" + g.ID, Name: g.Name, Amount: g.Spent, Kind: KindGroup, Color: color})
		for _, c := range g.Categories {
			if c.Spent > 0 {
				columns[2] = append(columns[2], Node{ID: "category:" + c.ID, Name: c.Name, Amount: c.Spent, Kind: KindCategory, Color: color, Parent: "group:" + g.ID})
			}
		}
	}
	// Saved is what went into savings categories plus what was left; without savings
	// categories it has no children.
	left := max(income-spent-moved, 0)
	if moved+left > 0 {
		columns[1] = append(columns[1], Node{ID: "saved", Name: "Saved", Amount: moved + left, Kind: KindSaved})
	}
	if moved > 0 {
		for _, c := range m.Savings {
			if c.Spent > 0 {
				columns[2] = append(columns[2], Node{ID: "category:" + c.ID, Name: c.Name, Amount: c.Spent, Kind: KindSaved, Parent: "saved"})
			}
		}
		if left > 0 {
			columns[2] = append(columns[2], Node{ID: "left-over", Name: "Left over", Amount: left, Kind: KindSaved, Parent: "saved"})
		}
	}

	// Heights, then each column centred in the tallest one.
	var tallest float64
	heights := [3]float64{}
	for c := range columns {
		minH := minNode
		if c < 2 {
			minH = minGroup
		}
		for i := range columns[c] {
			n := &columns[c][i]
			n.Column, n.X, n.W = c, columnX[c], nodeWidth
			n.H = math.Max(float64(n.Amount)*k, minH)
			heights[c] += n.H
		}
		heights[c] += nodeGap * float64(max(len(columns[c])-1, 0))
		tallest = math.Max(tallest, heights[c])
	}
	for c := range columns {
		y := margin + (tallest-heights[c])/2
		for i := range columns[c] {
			columns[c][i].Y = y
			y += columns[c][i].H + nodeGap
		}
	}
	s.Width, s.Height = sankeyWidth, tallest+2*margin

	// Flows stack from the middle of each node's edge, in the order of the nodes at
	// their other end, so they never cross inside a node.
	out, in := map[string]float64{}, map[string]float64{}
	sent := func(n Node, w float64) float64 { return n.Y + (n.H-w)/2 }
	totalOut, totalIn := map[string]float64{}, map[string]float64{}
	var pending []struct {
		from, to *Node
		amount   float64
	}
	link := func(from, to *Node, amount float64) {
		if amount <= 0 {
			return
		}
		totalOut[from.ID] += amount * k
		totalIn[to.ID] += amount * k
		pending = append(pending, struct {
			from, to *Node
			amount   float64
		}{from, to, amount})
	}
	for i := range columns[0] {
		for j := range columns[1] {
			l, r := &columns[0][i], &columns[1][j]
			link(l, r, float64(l.Amount)*float64(r.Amount)/float64(total))
		}
	}
	parents := map[string]*Node{}
	for j := range columns[1] {
		parents[columns[1][j].ID] = &columns[1][j]
	}
	for i := range columns[2] {
		c := &columns[2][i]
		link(parents[c.Parent], c, float64(c.Amount))
	}
	for _, p := range pending {
		w := p.amount * k
		y0 := sent(*p.from, totalOut[p.from.ID]) + out[p.from.ID]
		y1 := sent(*p.to, totalIn[p.to.ID]) + in[p.to.ID]
		out[p.from.ID] += w
		in[p.to.ID] += w
		x0, x1 := p.from.X+p.from.W, p.to.X
		xm := (x0 + x1) / 2
		s.Links = append(s.Links, Link{
			From: p.from.ID, To: p.to.ID, FromName: p.from.Name, ToName: p.to.Name,
			Amount: int64(math.Round(p.amount)), Kind: p.to.Kind, Color: p.to.Color,
			Path: fmt.Sprintf("M%.1f %.1fC%.1f %.1f %.1f %.1f %.1f %.1fL%.1f %.1fC%.1f %.1f %.1f %.1f %.1f %.1fZ",
				x0, y0, xm, y0, xm, y1, x1, y1, x1, y1+w, xm, y1+w, xm, y0+w, x0, y0+w),
		})
	}
	for _, col := range columns {
		s.Nodes = append(s.Nodes, col...)
	}
	return s
}
