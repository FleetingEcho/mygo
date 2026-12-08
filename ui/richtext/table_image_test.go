package richtext

import "testing"

// A table's pictures are as wide as their cells at most, and its columns
// make room for them, rather than take the width of the words beside them.
func TestTablePicturesStayInTheirCells(t *testing.T) {
	cell := `<td><a href="a.png"><img src="a.png" width="1600" height="1000"></a><br><sub>caption</sub></td>`
	doc := NewDocument(ParseHTML("<table><tr>" + cell + cell + "</tr></table>"))
	_, ed := chunkTester(t, doc, false)
	e := *ed
	pv := e.view(0, e.width)
	row, ok := pv.t.(*rowText)
	if !ok {
		t.Fatalf("no row: %T", pv.t)
	}
	if row.w < e.width*0.9 || row.w > e.width {
		t.Errorf("the table is %v wide in %v", row.w, e.width)
	}
	pictures := 0
	for _, r := range pv.runs {
		if r.attachment == nil {
			continue
		}
		column := row.edges[pictures+1] - row.edges[pictures]
		if r.ow > column || r.ow < column*0.8 {
			t.Errorf("picture %d is %v wide in a column of %v", pictures, r.ow, column)
		}
		if got := r.ow / r.oh; got < 1.55 || got > 1.65 {
			t.Errorf("picture %d lost its shape: %v by %v", pictures, r.ow, r.oh)
		}
		pictures++
	}
	if pictures != 2 {
		t.Fatalf("%d pictures", pictures)
	}
}
