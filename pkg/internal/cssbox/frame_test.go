package cssbox

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

var (
	navy = color.RGBA{0x14, 0x34, 0x66, 0xff}
	pale = color.RGBA{0xEA, 0xEF, 0xF5, 0xff}
	gold = color.RGBA{0xF5, 0xB4, 0x00, 0xff}
)

// recBorders is the report's "recommendation box": a hairline box in the
// fill colour with a thick navy bar on the left.
func recBorders() *docx.BoxBorders {
	hair := docx.Border{Style: "single", SizeEighthPt: 4, SpacePt: 4, Color: pale, HasColor: true}
	side := hair
	side.SpacePt = 8
	return &docx.BoxBorders{Top: hair, Bottom: hair, Right: side,
		Left: docx.Border{Style: "single", SizeEighthPt: 28, SpacePt: 8, Color: navy, HasColor: true}}
}

func recProps() docx.ParagraphProps {
	return docx.ParagraphProps{
		Borders: recBorders(),
		Shading: &docx.Shading{Fill: pale, HasFill: true},
		// 170 twips = 8.5pt; 120 twips = 6pt after.
		IndentLeft: 170, HasIndentLeft: true, IndentRight: 170, HasIndentRight: true,
		SpacingBefore: 0, HasSpacingBefore: true, SpacingAfter: 120, HasSpacingAfter: true,
	}
}

func textPara(props docx.ParagraphProps, text string) docx.Block {
	return docx.Block{Paragraph: &docx.Paragraph{Props: props, Content: []docx.ParaChild{{Run: &docx.Run{Text: text}}}}}
}

// lowerFramed lowers blocks and returns the body's children plus every log line.
func lowerFramed(t *testing.T, blocks ...docx.Block) ([]*lcssbox.Box, []string) {
	t.Helper()
	var logs []string
	d := &docx.Document{Body: blocks}
	r := style.NewResolver(d, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	return bodyOf(Lower(d, r)).Children, logs
}

func ptEq(l gcss.Length, want float64) bool {
	d := l.Value - want
	return l.Unit == gcss.UnitPt && d > -1e-9 && d < 1e-9
}

// TestFrameSingleParagraphGeometry pins Word's geometry for one bordered,
// shaded paragraph: the text stays at the indents, each border sits w:space
// outside it (margin = indent − space − width, so the 3.5pt bar hangs 3pt into
// the page margin), the fill covers the border box, and spacing stays outside.
func TestFrameSingleParagraphGeometry(t *testing.T) {
	kids, logs := lowerFramed(t, textPara(recProps(), "box"))
	if len(kids) != 1 || len(kids[0].Children) != 1 {
		t.Fatalf("lowered %d blocks, want 1 frame holding the paragraph", len(kids))
	}
	frame, para := kids[0].Style, kids[0].Children[0].Style
	if frame.BackgroundColor != pale {
		t.Errorf("background = %v, want %v", frame.BackgroundColor, pale)
	}
	if frame.BorderLeftStyle != "solid" || frame.BorderLeftColor != navy || !ptEq(frame.BorderLeftWidth, 3.5) {
		t.Errorf("left border = %s %v %v, want solid navy 3.5pt", frame.BorderLeftStyle, frame.BorderLeftColor, frame.BorderLeftWidth)
	}
	if !ptEq(frame.PaddingLeft, 8) || !ptEq(frame.MarginLeft, 8.5-8-3.5) {
		t.Errorf("left padding/margin = %v / %v, want 8pt / -3pt", frame.PaddingLeft, frame.MarginLeft)
	}
	if !ptEq(frame.PaddingRight, 8) || !ptEq(frame.MarginRight, 8.5-8-0.5) {
		t.Errorf("right padding/margin = %v / %v, want 8pt / 0pt", frame.PaddingRight, frame.MarginRight)
	}
	if frame.BorderTopColor != pale || frame.BorderBottomColor != pale || !ptEq(frame.MarginTop, 0) || !ptEq(frame.MarginBottom, 6) {
		t.Errorf("frame top/bottom = %v %v, margins %v / %v; want pale edges, spacing 0 / 6pt outside",
			frame.BorderTopColor, frame.BorderBottomColor, frame.MarginTop, frame.MarginBottom)
	}
	// The paragraph spans the frame's inner width (over its padding) and holds
	// the border's space above and below its text.
	if !ptEq(para.MarginLeft, -8) || !ptEq(para.PaddingLeft, 8) || !ptEq(para.PaddingTop, 4) || !ptEq(para.PaddingBottom, 4) ||
		!ptEq(para.MarginTop, 0) || !ptEq(para.MarginBottom, 0) {
		t.Errorf("paragraph margin-left %v padding %v/%v/%v margins %v/%v, want -8 / 8,4,4 / 0,0",
			para.MarginLeft, para.PaddingLeft, para.PaddingTop, para.PaddingBottom, para.MarginTop, para.MarginBottom)
	}
	// The run boxes must not inherit any decoration.
	if run := kids[0].Children[0].Children[0].Style; run.BackgroundColor.A != 0 || run.BorderLeftStyle == "solid" {
		t.Errorf("run inherited the paragraph decoration: bg %v, left %q", run.BackgroundColor, run.BorderLeftStyle)
	}
	if len(logs) != 0 {
		t.Errorf("unexpected logs: %v", logs)
	}
}

// TestFrameGroupsIdenticalBorders pins Word's border grouping: consecutive
// paragraphs with identical borders and indents draw one box — top and bottom
// borders once, the between border above each later paragraph, and the
// spacing between them inside the box as the upper paragraph's padding.
func TestFrameGroupsIdenticalBorders(t *testing.T) {
	p := recProps()
	p.Borders.Between = docx.Border{Style: "single", SizeEighthPt: 8, SpacePt: 2, Color: gold, HasColor: true}
	kids, _ := lowerFramed(t, textPara(p, "one"), textPara(p, "two"), textPara(p, "three"))
	if len(kids) != 1 || len(kids[0].Children) != 3 {
		t.Fatalf("lowered %d blocks, want one frame holding the three paragraphs", len(kids))
	}
	paras := kids[0].Children
	if paras[0].Style.BorderTopStyle == "solid" || paras[1].Style.BorderTopColor != gold || paras[2].Style.BorderTopColor != gold {
		t.Errorf("paragraph top edges = %q / %v / %v, want none then the gold between border twice",
			paras[0].Style.BorderTopStyle, paras[1].Style.BorderTopColor, paras[2].Style.BorderTopColor)
	}
	if !ptEq(paras[1].Style.BorderTopWidth, 1) || !ptEq(paras[1].Style.PaddingTop, 2) {
		t.Errorf("between = %v width, %v padding; want 1pt, 2pt", paras[1].Style.BorderTopWidth, paras[1].Style.PaddingTop)
	}
	// The 6pt spacing between paragraphs is padding, inside the frame's fill.
	if !ptEq(paras[0].Style.MarginBottom, 0) || !ptEq(paras[0].Style.PaddingBottom, 6) || !ptEq(paras[2].Style.MarginBottom, 0) {
		t.Errorf("first: margin %v padding %v, last margin %v; want 0 / 6pt gap / 0 (moved to the frame)",
			paras[0].Style.MarginBottom, paras[0].Style.PaddingBottom, paras[2].Style.MarginBottom)
	}
	for i, k := range paras {
		if k.Style.BackgroundColor.A != 0 {
			t.Errorf("paragraph %d paints its own fill %v; the shared fill belongs to the frame", i, k.Style.BackgroundColor)
		}
	}
}

// TestFrameGroupBreaks pins what ends a border group: different indents and
// an undecorated paragraph. Shading alone never groups. Inside a border group,
// differing shading moves the fill onto each paragraph, the gap taking the
// upper paragraph's fill.
func TestFrameGroupBreaks(t *testing.T) {
	indented := recProps()
	indented.IndentLeft = 720
	otherFill := recProps()
	otherFill.Shading = &docx.Shading{Fill: gold, HasFill: true}
	shaded := docx.ParagraphProps{Shading: &docx.Shading{Fill: gold, HasFill: true}, SpacingAfter: 240, HasSpacingAfter: true}
	otherShade := docx.ParagraphProps{Shading: &docx.Shading{Fill: pale, HasFill: true}}
	kids, _ := lowerFramed(t,
		textPara(recProps(), "a"), textPara(indented, "indented"),
		textPara(docx.ParagraphProps{}, "plain"),
		textPara(shaded, "s1"), textPara(shaded, "s2"), textPara(otherShade, "s3"),
		textPara(recProps(), "pale box"), textPara(otherFill, "gold box"))
	var shape []int
	for _, k := range kids {
		shape = append(shape, len(k.Children))
	}
	// a | indented | plain (a paragraph, 1 run) | s1 | s2 | s3 | pale+gold box
	if fmt.Sprint(shape) != "[1 1 1 1 1 1 2]" {
		t.Fatalf("children per lowered block = %v, want [1 1 1 1 1 1 2]", shape)
	}
	if kids[2].Style.BackgroundColor.A != 0 || kids[2].Style.BorderTopStyle == "solid" {
		t.Error("the plain paragraph picked up decoration")
	}
	// Shading without borders spans the text area only; its spacing after
	// stays outside (white) even though s2 has the same shading.
	if s := kids[3].Style; s.BackgroundColor != gold || s.PaddingLeft.Value != 0 || !ptEq(s.MarginLeft, 0) || !ptEq(s.MarginBottom, 12) {
		t.Errorf("shading-only frame: bg %v padding %v margin %v/%v, want gold / 0 / 0 / 12pt",
			s.BackgroundColor, s.PaddingLeft, s.MarginLeft, s.MarginBottom)
	}
	mixed := kids[6]
	if mixed.Style.BackgroundColor.A != 0 || mixed.Children[0].Style.BackgroundColor != pale || mixed.Children[1].Style.BackgroundColor != gold {
		t.Errorf("mixed fills: frame %v, paragraphs %v / %v; want none on the frame, pale and gold on the paragraphs",
			mixed.Style.BackgroundColor, mixed.Children[0].Style.BackgroundColor, mixed.Children[1].Style.BackgroundColor)
	}
	if !ptEq(mixed.Children[0].Style.PaddingBottom, 6) {
		t.Errorf("mixed fills: upper paragraph padding-bottom %v, want the 6pt gap in its own fill", mixed.Children[0].Style.PaddingBottom)
	}
}

// TestFrameListItemAndCell pins that a numbered paragraph and a paragraph in
// a table cell are framed too; a list item carries its decoration itself.
func TestFrameListItemAndCell(t *testing.T) {
	p := recProps()
	p.NumID, p.HasNum = 1, true
	d := &docx.Document{
		Numbering: &docx.Numbering{},
		Body: []docx.Block{
			textPara(p, "item"),
			{Table: &docx.Table{Grid: []docx.Twips{2000}, Rows: []docx.TableRow{{Cells: []docx.TableCell{{
				Blocks: []docx.Block{textPara(recProps(), "cell")},
			}}}}}},
		},
	}
	root := Lower(d, style.NewResolver(d, nil))
	var found []string
	var walk func(b *lcssbox.Box)
	walk = func(b *lcssbox.Box) {
		if b.Style.BorderLeftColor == navy && b.Style.BackgroundColor == pale {
			found = append(found, fmt.Sprint(b.Display == lcssbox.DisplayListItem))
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(root)
	if strings.Join(found, ",") != "true,false" {
		t.Errorf("framed boxes (is list item) = %v, want [true false]: the item itself, then the cell's frame", found)
	}
}

// TestFrameDegradationsLog pins the honest degradations: a bar border is not
// drawn, a border style CSS lacks is drawn as the nearest one, and a stripe
// shading is painted as its average colour — each with a log line.
func TestFrameDegradationsLog(t *testing.T) {
	p := docx.ParagraphProps{
		Borders: &docx.BoxBorders{
			Bar:  docx.Border{Style: "single", SizeEighthPt: 8},
			Left: docx.Border{Style: "wave", SizeEighthPt: 8},
			Top:  docx.Border{Style: "double", SizeEighthPt: 4},
		},
		Shading: &docx.Shading{Pattern: "diagStripe", Color: navy, HasColor: true},
	}
	kids, logs := lowerFramed(t, textPara(p, "x"))
	joined := strings.Join(logs, "\n")
	for _, want := range []string{"bar border", `"wave" drawn as solid`, "average colour"} {
		if !strings.Contains(joined, want) {
			t.Errorf("logs lack %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, `"double"`) {
		t.Errorf("double is exact and must not log:\n%s", joined)
	}
	cs := kids[0].Style
	// Word's sz is one line of a compound border; CSS double is line+gap+line.
	if cs.BorderTopStyle != "double" || !ptEq(cs.BorderTopWidth, 1.5) {
		t.Errorf("double top = %q %v, want double 1.5pt", cs.BorderTopStyle, cs.BorderTopWidth)
	}
	// No colour given: Word's "auto" border is black.
	if cs.BorderLeftColor != (color.RGBA{A: 0xff}) {
		t.Errorf("auto border colour = %v, want opaque black", cs.BorderLeftColor)
	}
	if want := (color.RGBA{0x8a, 0x9a, 0xb3, 0xff}); cs.BackgroundColor != want {
		t.Errorf("diagStripe background = %v, want the 50%% mix %v", cs.BackgroundColor, want)
	}
}

// TestTableAutoBorderIsBlack pins the table/cell side of the shared edge
// mapping: an absent or "auto" border colour is black. It used to stay the
// zero (transparent) colour, which hid every auto-coloured table border.
func TestTableAutoBorderIsBlack(t *testing.T) {
	cs := cellStyle(docx.CellProps{Borders: docx.BoxBorders{Top: docx.Border{Style: "single", SizeEighthPt: 8}}}, func(string, ...any) {})
	if cs.BorderTopColor != (color.RGBA{A: 0xff}) || cs.BorderTopStyle != "solid" {
		t.Errorf("auto cell border = %q %v, want solid opaque black", cs.BorderTopStyle, cs.BorderTopColor)
	}
}
