package css

import (
	"context"
	"strings"
	"testing"
)

// blocksWithStyles builds N stacked divs of height h px, applying per-index extra
// inline style (e.g. a break-after) so a test can attach break hints to specific
// blocks. styles[i] is appended to block i's style attribute.
func blocksWithStyles(h int, styles ...string) string {
	var b strings.Builder
	b.WriteString(`<html><body>`)
	for i, extra := range styles {
		_ = i
		b.WriteString(`<div style="height:` + itoa(h) + `px;margin:0;` + extra + `">x</div>`)
	}
	return b.String() + `</body></html>`
}

// TestBreakAfterAvoidKeepsPair: three equal blocks, page height fits ~2.5 of them.
// Without a hint, blocks 0+1 share page 0 and block 2 is alone on page 1. With
// break-after: avoid on block 1 (binding 1→2), a break between 1 and 2 is discouraged,
// so block 1 is carried to page 1 to stay with block 2: page 0 = {0}, page 1 = {1,2}.
func TestBreakAfterAvoidKeepsPair(t *testing.T) {
	const w = 400
	// Plain version to measure block height.
	plain := blocksWithStyles(100, "", "", "")
	blocks := measuredBlockHeights(t, plain, w)
	if len(blocks) != 3 {
		t.Fatalf("want 3 blocks, got %d", len(blocks))
	}
	bh := blocks[0].H
	pageH := 2*bh + bh/2 // fits 2 blocks, not 3

	// Sanity: without the hint, bucketing is {0,1},{2}.
	if got := bucketBlocks(blocks, pageH, w, nolog); len(got) != 2 ||
		len(got[0].blocks) != 2 || len(got[1].blocks) != 1 {
		t.Fatalf("baseline (no hint) buckets wrong: %d pages, sizes %v", len(got), bucketSizes(got))
	}

	// With break-after: avoid on block 1.
	hinted := blocksWithStyles(100, "", "break-after:avoid", "")
	hb := measuredBlockHeights(t, hinted, w)
	got := bucketBlocks(hb, pageH, w, nolog)
	if len(got) != 2 {
		t.Fatalf("hinted: want 2 pages, got %d (sizes %v)", len(got), bucketSizes(got))
	}
	if len(got[0].blocks) != 1 || got[0].blocks[0] != hb[0] {
		t.Errorf("page 0 should hold only block 0; got %d blocks", len(got[0].blocks))
	}
	if len(got[1].blocks) != 2 || got[1].blocks[0] != hb[1] || got[1].blocks[1] != hb[2] {
		t.Errorf("page 1 should hold blocks 1+2 (kept together); got %d blocks", len(got[1].blocks))
	}
}

// TestBreakBeforeAvoidKeepsPair: the same keep, expressed as break-before: avoid on
// block 2 (binding 1→2 from b's side).
func TestBreakBeforeAvoidKeepsPair(t *testing.T) {
	const w = 400
	blocks := measuredBlockHeights(t, blocksWithStyles(100, "", "", ""), w)
	bh := blocks[0].H
	pageH := 2*bh + bh/2

	hinted := blocksWithStyles(100, "", "", "break-before:avoid")
	hb := measuredBlockHeights(t, hinted, w)
	got := bucketBlocks(hb, pageH, w, nolog)
	if len(got) != 2 || len(got[0].blocks) != 1 || len(got[1].blocks) != 2 {
		t.Fatalf("break-before:avoid keep wrong: %d pages, sizes %v", len(got), bucketSizes(got))
	}
}

// TestBreakAvoidDroppedWhenPairTooTall: if the avoid-bound pair is itself taller than a
// page, the avoid is dropped and the plain overflow break stands (page 0 = {0,1},
// page 1 = {2}). Here each block is ~0.6 page tall, so two of them exceed a page.
func TestBreakAvoidDroppedWhenPairTooTall(t *testing.T) {
	const w = 400
	blocks := measuredBlockHeights(t, blocksWithStyles(100, "", "", ""), w)
	bh := blocks[0].H
	pageH := bh + bh*0.7 // fits 1 block but not 2 (a pair can't fit)

	hinted := blocksWithStyles(100, "", "break-after:avoid", "")
	hb := measuredBlockHeights(t, hinted, w)
	got := bucketBlocks(hb, pageH, w, nolog)
	// Each block alone fits; pairs don't. break-after:avoid on block 1 cannot be
	// honored (1+2 too tall), so it breaks normally: {0},{1},{2}.
	if len(got) != 3 {
		t.Fatalf("want 3 pages (avoid dropped, each block alone), got %d (sizes %v)", len(got), bucketSizes(got))
	}
}

// TestBreakAvoidChainOfThree: blocks 1,2,3 are avoid-chained (1 break-after:avoid,
// 2 break-after:avoid). A boundary that would split between 2 and 3 must carry the whole
// 1-2-3 chain to the next page when it fits.
func TestBreakAvoidChainOfThree(t *testing.T) {
	const w = 400
	blocks := measuredBlockHeights(t, blocksWithStyles(60, "", "break-after:avoid", "break-after:avoid", ""), w)
	if len(blocks) != 4 {
		t.Fatalf("want 4 blocks, got %d", len(blocks))
	}
	bh := blocks[0].H
	// Page fits ~3.5 blocks; without keep, page 0 = {0,1,2}, page 1 = {3}. Block 3 is
	// chained to 2 (and 2 to 1), so the chain 1-2-3 (3 blocks) moves together: page 0 =
	// {0}, page 1 = {1,2,3}.
	pageH := 3*bh + bh/2
	got := bucketBlocks(blocks, pageH, w, nolog)
	if len(got) != 2 || len(got[0].blocks) != 1 || len(got[1].blocks) != 3 {
		t.Fatalf("chain keep wrong: %d pages sizes %v, want {1},{3}", len(got), bucketSizes(got))
	}
}

// keepSrc is a 300px block, a 20px block with break-after: avoid (a heading kept
// with what follows), and a paragraph of n lines at a 20px line height.
func keepSrc(n int, extra string) string {
	var lines []string
	for i := range n {
		lines = append(lines, "line "+itoa(i))
	}
	return `<html><body style="margin:0"><div style="height:300px;margin:0">x</div>` +
		`<div style="height:20px;margin:0;break-after:avoid">heading</div>` +
		`<p style="margin:0;line-height:20px;` + extra + `">` + strings.Join(lines, "<br>") + `</p></body></html>`
}

// TestBreakAvoidSplitsNextWhenItsFirstLinesFit: break-after: avoid forbids only
// the break BETWEEN the heading and the paragraph. With room for three lines under
// the heading the paragraph splits there, as browsers and Word do, instead of the
// heading and paragraph both moving and leaving the page foot empty.
func TestBreakAvoidSplitsNextWhenItsFirstLinesFit(t *testing.T) {
	const w = 400
	blocks := measuredBlockHeights(t, keepSrc(6, ""), w)
	got := bucketBlocks(blocks, 380, w, nolog) // 300 + 20 + 3 lines of 20 = 380
	if len(got) != 2 || len(got[0].blocks) != 3 {
		t.Fatalf("pages %v, want page 0 = block, heading, head of the paragraph", bucketSizes(got))
	}
	if head := got[0].blocks[2]; len(head.Lines) != 3 {
		t.Errorf("paragraph head on page 0 has %d lines, want 3", len(head.Lines))
	}
}

// TestBreakAvoidCarriesHeadingWithLongParagraph: with room for only one line
// under the heading (fewer than orphans: 2), the paragraph cannot start on this
// page, so the heading moves with it — even though heading plus paragraph are
// taller than a page: the paragraph then splits on the new page. This used to drop
// the avoid and strand the heading at the page foot.
func TestBreakAvoidCarriesHeadingWithLongParagraph(t *testing.T) {
	const w = 400
	blocks := measuredBlockHeights(t, keepSrc(30, ""), w)
	var logged bool
	got := bucketBlocks(blocks, 340, w, func(string, ...any) { logged = true })
	if len(got) < 2 || len(got[0].blocks) != 1 {
		t.Fatalf("pages %v, want page 0 = the first block alone", bucketSizes(got))
	}
	if len(got[1].blocks) != 2 || got[1].blocks[0] != blocks[1] {
		t.Errorf("page 1 = %d blocks, want the heading then the paragraph's head", len(got[1].blocks))
	}
	if logged {
		t.Error("the avoid was reported as dropped")
	}
}

// TestBreakAvoidFromLastChild: a break-after: avoid on the LAST child of a block
// applies to the break after the block (CSS Fragmentation §3.1), so a list whose
// last item keeps with the next paragraph stays with it.
func TestBreakAvoidFromLastChild(t *testing.T) {
	const w = 400
	src := `<html><body style="margin:0"><div style="height:300px;margin:0">x</div>` +
		`<div style="margin:0"><div style="height:20px;margin:0">item</div>` +
		`<div style="height:20px;margin:0;break-after:avoid">last item</div></div>` +
		`<div style="height:60px;margin:0;break-inside:avoid">kept</div></body></html>`
	blocks := measuredBlockHeights(t, src, w)
	got := bucketBlocks(blocks, 380, w, nolog)
	if len(got) != 2 || len(got[0].blocks) != 1 || len(got[1].blocks) != 2 {
		t.Fatalf("pages %v, want {block} {list, kept}", bucketSizes(got))
	}
}

// TestSplitMixedBlockHonoursAvoid: inside a split container the break between two
// children honours break-after: avoid too — the heading child moves to the next
// page with the child below it instead of ending this one.
func TestSplitMixedBlockHonoursAvoid(t *testing.T) {
	const w = 400
	src := `<html><body style="margin:0"><section style="margin:0">` +
		`<div style="height:300px;margin:0">x</div>` +
		`<div style="height:20px;margin:0;break-after:avoid">heading</div>` +
		`<div style="height:60px;margin:0;break-inside:avoid">kept</div>` +
		`</section></body></html>`
	section := measuredBlockHeights(t, src, w)[0]
	res := splitAnyBlockForPage(section, section.Y+340, 2, 2)
	if res.head == nil || res.tail == nil {
		t.Fatalf("section did not split")
	}
	if n := len(inFlowChildren(res.head)); n != 1 {
		t.Errorf("head holds %d children, want 1 (the heading follows the kept block)", n)
	}
}

func nolog(string, ...any) {}

func bucketSizes(bs []pageBucket) []int {
	out := make([]int, len(bs))
	for i := range bs {
		out[i] = len(bs[i].blocks)
	}
	return out
}

// keep context import used (buildRoot/measuredBlockHeights take it indirectly).
var _ = context.Background
