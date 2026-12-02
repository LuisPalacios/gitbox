package git

// The lane layout of the History graph (#548). It is a pure function: the
// reader in graph.go hands it commits in topological order (children before
// their parents) and it says, for each row, which column the node sits in
// and which lanes enter, pass and leave the row. The window draws each row
// from that alone, so a row never needs to know its neighbours.

// LayoutCommit is what the layout needs to know about one commit.
type LayoutCommit struct {
	Hash    string
	Parents []string
}

// GraphEdge is one lane segment of a row.
type GraphEdge struct {
	// Lane is the column the segment starts or ends in.
	Lane int `json:"lane"`
	// Main marks the default branch's first-parent line, drawn darker.
	Main bool `json:"main,omitempty"`
	// Dashed marks the line from the unsaved changes to the commit they sit on.
	Dashed bool `json:"dashed,omitempty"`
}

// LayoutRow is the layout of one row.
type LayoutRow struct {
	// Col is the node's column.
	Col int `json:"col"`
	// In are the lanes that end in the node from the top of the row: the
	// node's own lane and every other lane that waited for this commit.
	In []GraphEdge `json:"in"`
	// Through are the lanes that cross the row without touching the node.
	Through []GraphEdge `json:"through"`
	// Out are the lanes the node continues into at the bottom of the row,
	// one per parent, in the parents' order.
	Out []GraphEdge `json:"out"`
	// Main marks a node on the default branch's first-parent line.
	Main bool `json:"main,omitempty"`
}

type lane struct {
	want   string // the commit this lane waits for; "" is a free lane
	main   bool
	dashed bool
}

// LayoutGraph lays out commits given children first. mainTip is the default
// branch's tip; its first-parent line is marked Main. A parent that is not
// among the commits (history not loaded yet) keeps its lane open to the end.
func LayoutGraph(commits []LayoutCommit, mainTip string) []LayoutRow {
	rows := make([]LayoutRow, 0, len(commits))
	var lanes []lane
	mainNext := mainTip
	for _, c := range commits {
		var row LayoutRow
		col := -1
		for i, l := range lanes {
			if l.want != "" && l.want == c.Hash {
				if col < 0 {
					col = i
				}
				row.In = append(row.In, GraphEdge{Lane: i, Main: l.main, Dashed: l.dashed})
			} else if l.want != "" {
				row.Through = append(row.Through, GraphEdge{Lane: i, Main: l.main, Dashed: l.dashed})
			}
		}
		// The lanes that waited for this commit end here.
		for _, e := range row.In {
			lanes[e.Lane] = lane{}
		}
		if col < 0 {
			// A tip nothing points to yet: the first free column.
			col = freeLane(&lanes, -1)
		}
		row.Col = col
		row.Main = c.Hash != "" && c.Hash == mainNext
		if row.Main {
			mainNext = ""
			if len(c.Parents) > 0 {
				mainNext = c.Parents[0]
			}
		}
		// A worktree pseudo-row (empty hash) draws its line dashed.
		dashed := c.Hash == ""
		for i, p := range c.Parents {
			// The first parent continues the node's own lane, even when
			// another lane already waits for it: the lanes meet at the
			// parent's row. A merge's other parents join a lane that waits
			// for them, or open a new one.
			target := col
			if i > 0 {
				if j := wantedBy(lanes, p); j >= 0 {
					lanes[j].dashed = lanes[j].dashed && dashed
					row.Out = append(row.Out, GraphEdge{Lane: j, Main: lanes[j].main, Dashed: lanes[j].dashed})
					continue
				}
				if lanes[col].want != "" {
					target = freeLane(&lanes, col)
				}
			}
			l := lane{want: p, main: row.Main && i == 0, dashed: dashed}
			lanes[target] = l
			row.Out = append(row.Out, GraphEdge{Lane: target, Main: l.main, Dashed: l.dashed})
		}
		rows = append(rows, row)
	}
	return rows
}

// wantedBy returns the lane that waits for hash, or -1.
func wantedBy(lanes []lane, hash string) int {
	for i, l := range lanes {
		if l.want == hash {
			return i
		}
	}
	return -1
}

// freeLane returns the first free lane right of after (or the first free
// lane at all when after is negative), growing the lanes when none is free.
func freeLane(lanes *[]lane, after int) int {
	for i := after + 1; i < len(*lanes); i++ {
		if (*lanes)[i].want == "" {
			return i
		}
	}
	if after >= 0 {
		// Nothing free to the right: any free lane still beats a new one.
		for i := 0; i < after && i < len(*lanes); i++ {
			if (*lanes)[i].want == "" {
				return i
			}
		}
	}
	*lanes = append(*lanes, lane{})
	return len(*lanes) - 1
}
