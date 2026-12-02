package git

import (
	"fmt"
	"slices"
	"testing"
)

// checkLayout replays rows lane by lane: every lane that enters a row must
// wait for that row's commit, every open lane must cross or end in the row,
// and each parent leaves through a lane that waits for it. complete asks
// that no lane stays open after the last row, as in a whole history.
func checkLayout(commits []LayoutCommit, rows []LayoutRow, complete bool) error {
	if len(rows) != len(commits) {
		return fmt.Errorf("%d rows for %d commits", len(rows), len(commits))
	}
	open := map[int]string{}
	for r, row := range rows {
		c := commits[r]
		seen := map[int]bool{}
		for _, e := range row.In {
			if open[e.Lane] != c.Hash || c.Hash == "" {
				return fmt.Errorf("row %d: lane %d enters waiting for %q", r, e.Lane, open[e.Lane])
			}
			seen[e.Lane] = true
		}
		for _, e := range row.Through {
			if w, ok := open[e.Lane]; !ok || w == c.Hash || e.Lane == row.Col {
				return fmt.Errorf("row %d: lane %d crosses wrongly", r, e.Lane)
			}
			seen[e.Lane] = true
		}
		if len(seen) != len(open) {
			return fmt.Errorf("row %d: %d open lanes, %d drawn", r, len(open), len(seen))
		}
		if len(row.In) > 0 && !slices.ContainsFunc(row.In, func(e GraphEdge) bool { return e.Lane == row.Col }) {
			return fmt.Errorf("row %d: node outside its incoming lanes", r)
		}
		if len(row.In) == 0 && open[row.Col] != "" {
			return fmt.Errorf("row %d: a new tip on a busy lane", r)
		}
		for _, e := range row.In {
			delete(open, e.Lane)
		}
		if len(row.Out) != len(c.Parents) {
			return fmt.Errorf("row %d: %d out lanes for %d parents", r, len(row.Out), len(c.Parents))
		}
		for i, p := range c.Parents {
			lane := row.Out[i].Lane
			if w, ok := open[lane]; ok && w != p {
				return fmt.Errorf("row %d: parent %q joins a lane waiting for %q", r, p, w)
			}
			open[lane] = p
		}
	}
	if complete && len(open) > 0 {
		return fmt.Errorf("%d lanes left open", len(open))
	}
	return nil
}

func lc(hash string, parents ...string) LayoutCommit {
	return LayoutCommit{Hash: hash, Parents: parents}
}

func TestLayoutGraph(t *testing.T) {
	tests := []struct {
		name    string
		commits []LayoutCommit
		main    string
		cols    []int
		width   int
	}{
		{name: "line", commits: []LayoutCommit{lc("c", "b"), lc("b", "a"), lc("a")}, main: "c", cols: []int{0, 0, 0}, width: 1},
		{name: "merge", commits: []LayoutCommit{lc("m", "a", "f"), lc("f", "b"), lc("a", "b"), lc("b")}, main: "m", cols: []int{0, 1, 0, 0}, width: 2},
		{name: "octopus", commits: []LayoutCommit{lc("o", "a", "b", "c"), lc("c", "r"), lc("b", "r"), lc("a", "r"), lc("r")}, main: "o", cols: []int{0, 2, 1, 0, 0}, width: 3},
		{name: "two roots", commits: []LayoutCommit{lc("m", "a", "x"), lc("x"), lc("a")}, main: "m", cols: []int{0, 1, 0}, width: 2},
		{name: "two tips", commits: []LayoutCommit{lc("t1", "b"), lc("t2", "b"), lc("b")}, main: "t1", cols: []int{0, 1, 0}, width: 2},
		{name: "unsaved row", commits: []LayoutCommit{lc("", "h"), lc("t", "h"), lc("h")}, main: "t", cols: []int{0, 1, 0}, width: 2},
		{name: "unloaded parent", commits: []LayoutCommit{lc("c", "b")}, main: "c", cols: []int{0}, width: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := LayoutGraph(tt.commits, tt.main)
			if err := checkLayout(tt.commits, rows, tt.name != "unloaded parent"); err != nil {
				t.Fatal(err)
			}
			cols, width := []int{}, 0
			for _, r := range rows {
				cols = append(cols, r.Col)
				for _, set := range [][]GraphEdge{r.In, r.Through, r.Out} {
					for _, e := range set {
						width = max(width, e.Lane+1)
					}
				}
				width = max(width, r.Col+1)
			}
			if !slices.Equal(cols, tt.cols) || width != tt.width {
				t.Errorf("cols %v width %d, want %v width %d", cols, width, tt.cols, tt.width)
			}
		})
	}
}

func TestLayoutGraphMainAndDashedLines(t *testing.T) {
	commits := []LayoutCommit{lc("", "h"), lc("t", "h"), lc("h", "a", "f"), lc("f", "a"), lc("a")}
	rows := LayoutGraph(commits, "h")
	if !rows[0].Out[0].Dashed || rows[1].Out[0].Dashed {
		t.Errorf("the unsaved line must be dashed and a branch's line solid: %+v %+v", rows[0], rows[1])
	}
	if !rows[2].Main || rows[3].Main || !rows[4].Main || !rows[2].Out[0].Main || rows[2].Out[1].Main {
		t.Errorf("only the default branch's first-parent line is main: %+v", rows)
	}
}

// FuzzGraphLayout lays out random histories: any order of children before
// parents, merges of any width, several roots and duplicated parents.
func FuzzGraphLayout(f *testing.F) {
	f.Add([]byte{3, 1, 2, 0, 1, 0})
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{5, 4, 3, 2, 1, 7, 7, 1, 9, 0, 2, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128 {
			return
		}
		n := len(data)/2 + 1
		commits := make([]LayoutCommit, n)
		for i := range commits {
			commits[i].Hash = fmt.Sprintf("c%d", i)
		}
		// Each byte pair gives commit i up to four parents among the later
		// (older) commits, so the order stays children first.
		for i := 0; i+1 < n; i++ {
			count := int(data[2*i] % 5)
			for k := 0; k < count && 2*i+1 < len(data); k++ {
				j := i + 1 + (int(data[2*i+1])+k*7)%(n-i-1)
				commits[i].Parents = append(commits[i].Parents, commits[j].Hash)
			}
		}
		if len(data) > 0 && data[0]%3 == 0 {
			commits = append([]LayoutCommit{{Parents: []string{commits[0].Hash}}}, commits...)
		}
		main := commits[len(commits)-1].Hash
		if len(data) > 1 {
			main = commits[int(data[1])%len(commits)].Hash
		}
		rows := LayoutGraph(commits, main)
		if err := checkLayout(commits, rows, true); err != nil {
			t.Fatal(err)
		}
		// Any prefix is a page: its lanes must hold too.
		cut := len(commits) / 2
		if err := checkLayout(commits[:cut], LayoutGraph(commits[:cut], main), false); err != nil {
			t.Fatalf("prefix: %v", err)
		}
	})
}
