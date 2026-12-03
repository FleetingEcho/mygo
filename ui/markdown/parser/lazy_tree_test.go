package parser

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestLazyChunkDeterministicPriorities(t *testing.T) {
	var a, b lazyChunkTree
	seen := make(map[uint64]bool)
	for i := 0; i < 20000; i++ {
		text := fmt.Sprintf("chunk-%d", i)
		ca := a.newChunk(text, nil)
		cb := b.newChunk(text, nil)
		if ca.pri != cb.pri {
			t.Fatalf("priority %d = %d and %d in identical sequences", i, ca.pri, cb.pri)
		}
		if seen[ca.pri] {
			t.Fatalf("duplicate priority %d at chunk %d", ca.pri, i)
		}
		seen[ca.pri] = true
	}
	if a.id != 20000 || b.id != 20000 {
		t.Fatalf("ids = %d and %d, want 20000", a.id, b.id)
	}
	if got := a.newChunk("", nil); got != nil {
		t.Fatal("empty text made a chunk")
	}
	if a.id != 20000 {
		t.Fatalf("empty text advanced id to %d", a.id)
	}
}

func TestLazyChunkLocateBoundariesAndUTF8(t *testing.T) {
	var tree lazyChunkTree
	model := []string{"a", "é", "💥", "z"}
	for _, text := range model {
		tree.root = mergeLazyChunks(tree.root, tree.newChunk(text, nil))
	}
	nodes := checkLazyChunkModel(t, tree.root, model, true)
	wantOffsets := []int{0, 1, 3, 7}
	for i, want := range wantOffsets {
		if got := lazyChunkOffset(nodes[i]); got != want {
			t.Errorf("chunk %d offset = %d, want %d", i, got, want)
		}
	}

	total := lazyChunkSize(tree.root)
	if total != 8 {
		t.Fatalf("size = %d, want 8", total)
	}
	for offset := 0; offset < total; offset++ {
		wantChunk, wantLocal := 0, offset
		for wantLocal >= len(model[wantChunk]) {
			wantLocal -= len(model[wantChunk])
			wantChunk++
		}
		gotChunk, gotLocal := tree.locate(offset)
		if gotChunk != nodes[wantChunk] || gotLocal != wantLocal {
			t.Errorf("locate(%d) = chunk %p local %d, want chunk %d (%p) local %d",
				offset, gotChunk, gotLocal, wantChunk, nodes[wantChunk], wantLocal)
		}
	}
	for _, offset := range []int{-1, total, total + 1} {
		if c, local := tree.locate(offset); c != nil || local != 0 {
			t.Errorf("locate(%d) = %p, %d, want nil, 0", offset, c, local)
		}
	}
	if c, local := tree.locate(1); c != nodes[1] || local != 0 {
		t.Errorf("chunk boundary locate(1) = %p, %d, want second chunk, 0", c, local)
	}
	if c, local := tree.locate(2); c != nodes[1] || local != 1 {
		t.Errorf("UTF-8 interior locate(2) = %p, %d, want second chunk, 1", c, local)
	}

	root := tree.root
	if left, right := tree.split(root, 0); left != nil || right != root {
		t.Error("split at zero did not retain the root")
	}
	if left, right := tree.split(root, total); left != root || right != nil {
		t.Error("split at end did not retain the root")
	}
}

func TestLazyChunkDocumentState(t *testing.T) {
	docs := []*Document{{}, {}, {}, {}}
	var tree lazyChunkTree
	for i, text := range []string{"a", "bc", "de"} {
		tree.root = mergeLazyChunks(tree.root, tree.newChunk(text, docs[i]))
	}
	original := checkLazyChunkModel(t, tree.root, []string{"a", "bc", "de"}, true)

	left, right := tree.split(tree.root, 3)
	checkLazyChunkModel(t, left, []string{"a", "bc"}, false)
	checkLazyChunkModel(t, right, []string{"de"}, false)
	tree.root = mergeLazyChunks(left, right)
	exact := checkLazyChunkModel(t, tree.root, []string{"a", "bc", "de"}, true)
	for i, c := range exact {
		if c != original[i] || c.doc != docs[i] {
			t.Errorf("exact split and merge replaced chunk %d or its doc", i)
		}
	}

	left, right = tree.split(tree.root, 2)
	leftNodes := checkLazyChunkModel(t, left, []string{"a", "b"}, false)
	rightNodes := checkLazyChunkModel(t, right, []string{"c", "de"}, false)
	if leftNodes[0].doc != docs[0] || leftNodes[1].doc != nil {
		t.Error("left arbitrary split did not retain the prefix doc and clear the divided doc")
	}
	if rightNodes[0].doc != nil || rightNodes[1].doc != docs[2] {
		t.Error("right arbitrary split did not clear the divided doc and retain the suffix doc")
	}
	tree.root = mergeLazyChunks(left, right)
	joined := checkLazyChunkModel(t, tree.root, []string{"a", "b", "c", "de"}, true)
	wantDocs := []*Document{docs[0], nil, nil, docs[2]}
	for i, want := range wantDocs {
		if joined[i].doc != want {
			t.Errorf("joined chunk %d doc = %p, want %p", i, joined[i].doc, want)
		}
	}

	tree.replace(3, 3, "X", docs[3])
	withInsert := checkLazyChunkModel(t, tree.root, []string{"a", "b", "c", "X", "de"}, false)
	if withInsert[3].doc != docs[3] || withInsert[4].doc != docs[2] {
		t.Error("replacement did not assign the inserted doc and retain the suffix doc")
	}
}

func TestLazyChunkEarlySplitMergeRetainsChunks(t *testing.T) {
	const count = 20000
	var tree lazyChunkTree
	model := make([]string, count)
	for i := range model {
		model[i] = "x"
		tree.root = mergeLazyChunks(tree.root, tree.newChunk("x", nil))
	}
	nodes := checkLazyChunkModel(t, tree.root, model, true)
	type links struct {
		left, right, parent *lazyChunk
		size                int
	}
	before := make(map[*lazyChunk]links, count)
	for _, c := range nodes {
		before[c] = links{c.left, c.right, c.parent, c.size}
	}
	originalRoot, originalID := tree.root, tree.id

	left, right := tree.split(tree.root, 7)
	checkLazyChunkModel(t, left, model[:7], false)
	checkLazyChunkModel(t, right, model[7:], false)
	tree.root = mergeLazyChunks(left, right)
	after := checkLazyChunkModel(t, tree.root, model, true)
	if tree.root != originalRoot {
		t.Error("early split and merge changed the root")
	}
	if tree.id != originalID {
		t.Errorf("exact split created %d chunks", tree.id-originalID)
	}
	changed := 0
	for i, c := range after {
		if c != nodes[i] {
			t.Fatalf("chunk %d was replaced", i)
		}
		old := before[c]
		if c.left != old.left || c.right != old.right || c.parent != old.parent || c.size != old.size {
			changed++
		}
	}
	if changed != 0 {
		t.Errorf("split and merge left %d changed nodes", changed)
	}
}

func TestLazyChunkDeterministicRandomOperations(t *testing.T) {
	const initialChunks = 20000
	var tree lazyChunkTree
	model := make([]string, 0, initialChunks)
	for i := 0; i < initialChunks; i++ {
		text := fmt.Sprintf("c%05d-", i)
		switch i % 3 {
		case 0:
			text += "é"
		case 1:
			text += "💥"
		default:
			text += "x"
		}
		tree.root = mergeLazyChunks(tree.root, tree.newChunk(text, nil))
		model = append(model, text)
	}
	checkLazyChunkModel(t, tree.root, model, true)

	rng := rand.New(rand.NewSource(0x4c617a794368756e))
	inserted := []string{"q", "é", "💥", "a\x00b", "界\n", "longer ASCII"}
	for step := 0; step < 400; step++ {
		total := lazyModelSize(model)
		op := rng.Intn(4)
		if total == 0 {
			op = 0
		}
		if !t.Run(fmt.Sprintf("step-%d-op-%d", step, op), func(t *testing.T) {
			switch op {
			case 0: // Insert, including an empty document.
				at := rng.Intn(total + 1)
				text := inserted[rng.Intn(len(inserted))]
				tree.replace(at, at, text, nil)
				model = lazyModelReplace(model, at, at, text)
			case 1: // Delete an arbitrary byte range.
				from := rng.Intn(total)
				to := from + rng.Intn(total-from+1)
				tree.replace(from, to, "", nil)
				model = lazyModelReplace(model, from, to, "")
			case 2: // Split both ways, check both roots, and merge them again.
				at := rng.Intn(total + 1)
				left, right := tree.split(tree.root, at)
				wantLeft, wantRight := lazyModelSplit(model, at)
				checkLazyChunkModel(t, left, wantLeft, false)
				checkLazyChunkModel(t, right, wantRight, false)
				tree.root = mergeLazyChunks(left, right)
				model = make([]string, 0, len(wantLeft)+len(wantRight))
				model = append(model, wantLeft...)
				model = append(model, wantRight...)
			case 3: // Replace with UTF-8 and raw bytes at arbitrary boundaries.
				from := rng.Intn(total)
				to := from + rng.Intn(total-from+1)
				text := inserted[rng.Intn(len(inserted))]
				tree.replace(from, to, text, nil)
				model = lazyModelReplace(model, from, to, text)
			}
			checkLazyChunkModel(t, tree.root, model, step == 399)
		}) {
			t.FailNow()
		}
	}
}

func TestLazyChunkMeasuresAndMetadata(t *testing.T) {
	var tree lazyChunkTree
	chunks := []*lazyChunk{}
	for i, text := range []string{"a", "bc", "de"} {
		chunk := tree.newChunk(text, nil)
		chunk.metadata = i + 1
		chunks = append(chunks, chunk)
		tree.root = mergeLazyChunks(tree.root, chunk)
	}
	for i, measure := range []int{2, 3, 5} {
		(SourceChunk{chunks[i]}).SetMeasure(measure)
	}
	for i, want := range []int{0, 2, 5} {
		if got := (SourceChunk{chunks[i]}).MeasureStart(); got != want {
			t.Fatalf("chunk %d measure start = %d, want %d", i, got, want)
		}
	}
	left, right := tree.split(tree.root, 2)
	leftNodes := checkLazyChunkModel(t, left, []string{"a", "b"}, false)
	rightNodes := checkLazyChunkModel(t, right, []string{"c", "de"}, false)
	if rightNodes[1].metadata != 3 || rightNodes[1].measure != 5 {
		t.Fatal("split changed retained chunk metadata or measure")
	}
	(SourceChunk{leftNodes[1]}).SetMeasure(1)
	(SourceChunk{rightNodes[0]}).SetMeasure(1)
	tree.root = mergeLazyChunks(left, right)
	tree.replace(3, 3, "X", nil)
	nodes := checkLazyChunkModel(t, tree.root, []string{"a", "b", "c", "X", "de"}, false)
	(SourceChunk{nodes[3]}).SetMeasure(4)
	if got := (SourceChunk{nodes[4]}).MeasureStart(); got != 8 {
		t.Fatalf("retained tail measure start = %d, want 8", got)
	}
}

// checkLazyChunkModel validates heap ordering, sizes, parent pointers,
// unique nodes and priorities, inorder text, and lazy absolute offsets.
func checkLazyChunkModel(t *testing.T, root *lazyChunk, model []string, allOffsets bool) []*lazyChunk {
	t.Helper()
	if root != nil && root.parent != nil {
		t.Fatal("root has a parent")
	}
	nodes := make([]*lazyChunk, 0, len(model))
	seenNodes := make(map[*lazyChunk]bool, len(model))
	seenPriorities := make(map[uint64]bool, len(model))
	var walk func(*lazyChunk, *lazyChunk) int
	walk = func(c, parent *lazyChunk) int {
		if c == nil {
			return 0
		}
		if seenNodes[c] {
			t.Fatal("chunk occurs more than once in the tree")
		}
		seenNodes[c] = true
		if seenPriorities[c.pri] {
			t.Fatalf("priority %d occurs more than once", c.pri)
		}
		seenPriorities[c.pri] = true
		if c.parent != parent {
			t.Fatalf("chunk %p has parent %p, want %p", c, c.parent, parent)
		}
		if c.text == "" {
			t.Fatal("tree contains an empty chunk")
		}
		if c.left != nil && c.left.pri >= c.pri {
			t.Fatalf("left priority %d is not below parent priority %d", c.left.pri, c.pri)
		}
		if c.right != nil && c.right.pri >= c.pri {
			t.Fatalf("right priority %d is not below parent priority %d", c.right.pri, c.pri)
		}
		leftSize := walk(c.left, c)
		nodes = append(nodes, c)
		rightSize := walk(c.right, c)
		wantSize := leftSize + len(c.text) + rightSize
		if c.size != wantSize {
			t.Fatalf("chunk %q size = %d, want %d", c.text, c.size, wantSize)
		}
		return wantSize
	}
	if got, want := walk(root, nil), lazyModelSize(model); got != want {
		t.Fatalf("tree has %d bytes, model has %d", got, want)
	}
	if len(nodes) != len(model) {
		t.Fatalf("tree has %d chunks, model has %d", len(nodes), len(model))
	}
	offset := 0
	for i, c := range nodes {
		if c.text != model[i] {
			t.Fatalf("chunk %d text = %q, want %q", i, c.text, model[i])
		}
		if allOffsets || i%251 == 0 || i == len(nodes)-1 {
			if got := lazyChunkOffset(c); got != offset {
				t.Fatalf("chunk %d lazy offset = %d, want %d", i, got, offset)
			}
		}
		offset += len(c.text)
	}
	return nodes
}

func lazyModelSize(chunks []string) int {
	size := 0
	for _, text := range chunks {
		size += len(text)
	}
	return size
}

func lazyModelSplit(chunks []string, at int) (left, right []string) {
	if at < 0 || at > lazyModelSize(chunks) {
		panic("model split out of bounds")
	}
	left = make([]string, 0, len(chunks))
	right = make([]string, 0, len(chunks))
	position := 0
	for _, text := range chunks {
		end := position + len(text)
		switch {
		case at <= position:
			right = append(right, text)
		case at >= end:
			left = append(left, text)
		default:
			local := at - position
			left = append(left, text[:local])
			right = append(right, text[local:])
		}
		position = end
	}
	return left, right
}

func lazyModelReplace(chunks []string, from, to int, text string) []string {
	left, rest := lazyModelSplit(chunks, from)
	_, right := lazyModelSplit(rest, to-from)
	result := make([]string, 0, len(left)+len(right)+1)
	result = append(result, left...)
	if text != "" {
		result = append(result, text)
	}
	result = append(result, right...)
	return result
}
