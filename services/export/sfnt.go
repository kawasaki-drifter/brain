package export

import (
	"encoding/binary"
	"fmt"
)

// fontMetrics is the subset of an embedded TrueType (sfnt) font's own tables this renderer needs to
// build a PDF simple-font Widths array and FontDescriptor — no third-party font library (addendum §4:
// "no new go.mod dependency"), just the sfnt table layout, which is a fixed binary format read with
// encoding/binary.
//
// Only the printable-ASCII range (32..126) is resolved: every string this renderer draws (claim text,
// classification marks, chunk ids) is filtered to that range (see sanitizeASCII) before it reaches a
// content stream, so a simple TrueType font with WinAnsiEncoding over FirstChar..LastChar=32..126 is
// enough — no CID/Type0 complexity for a Latin-only ledger.
type fontMetrics struct {
	unitsPerEm               uint16
	ascender, descender      int16
	xMin, yMin, xMax, yMax   int16
	capHeight                int16      // 0 when the font has no OS/2 table or OS/2.version < 2 (no sCapHeight field)
	glyphIndex, advanceWidth [95]uint16 // index i <-> rune(32+i)
}

// parseSFNT reads the tables fontMetrics needs out of a raw TrueType font file. It does not validate
// the font beyond what it reads — a malformed table produces an error, never a guess.
func parseSFNT(data []byte) (*fontMetrics, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("export: sfnt: file too short (%d bytes)", len(data))
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	type tableEntry struct{ off, length int }
	tables := make(map[string]tableEntry, numTables)
	const dirStart = 12
	for i := 0; i < numTables; i++ {
		rec := data[dirStart+i*16 : dirStart+i*16+16]
		if len(rec) < 16 {
			return nil, fmt.Errorf("export: sfnt: truncated table directory")
		}
		tag := string(rec[0:4])
		off := int(binary.BigEndian.Uint32(rec[8:12]))
		length := int(binary.BigEndian.Uint32(rec[12:16]))
		tables[tag] = tableEntry{off, length}
	}
	get := func(tag string) ([]byte, error) {
		e, ok := tables[tag]
		if !ok {
			return nil, fmt.Errorf("export: sfnt: no %q table", tag)
		}
		if e.off < 0 || e.off+e.length > len(data) || e.length < 0 {
			return nil, fmt.Errorf("export: sfnt: %q table out of range", tag)
		}
		return data[e.off : e.off+e.length], nil
	}

	head, err := get("head")
	if err != nil {
		return nil, err
	}
	if len(head) < 44 {
		return nil, fmt.Errorf("export: sfnt: head table too short")
	}
	fm := &fontMetrics{
		unitsPerEm: binary.BigEndian.Uint16(head[18:20]),
		xMin:       int16(binary.BigEndian.Uint16(head[36:38])),
		yMin:       int16(binary.BigEndian.Uint16(head[38:40])),
		xMax:       int16(binary.BigEndian.Uint16(head[40:42])),
		yMax:       int16(binary.BigEndian.Uint16(head[42:44])),
	}
	if fm.unitsPerEm == 0 {
		return nil, fmt.Errorf("export: sfnt: head.unitsPerEm is 0")
	}

	hhea, err := get("hhea")
	if err != nil {
		return nil, err
	}
	if len(hhea) < 36 {
		return nil, fmt.Errorf("export: sfnt: hhea table too short")
	}
	fm.ascender = int16(binary.BigEndian.Uint16(hhea[4:6]))
	fm.descender = int16(binary.BigEndian.Uint16(hhea[6:8]))
	numberOfHMetrics := int(binary.BigEndian.Uint16(hhea[34:36]))
	if numberOfHMetrics == 0 {
		return nil, fmt.Errorf("export: sfnt: hhea.numberOfHMetrics is 0")
	}

	hmtx, err := get("hmtx")
	if err != nil {
		return nil, err
	}
	if len(hmtx) < numberOfHMetrics*4 {
		return nil, fmt.Errorf("export: sfnt: hmtx table shorter than numberOfHMetrics implies")
	}
	advanceOf := func(glyph int) (uint16, error) {
		if glyph < numberOfHMetrics {
			return binary.BigEndian.Uint16(hmtx[glyph*4 : glyph*4+2]), nil
		}
		// Monospaced tail: glyphs beyond numberOfHMetrics share the last recorded advance width
		// (sfnt spec, "hmtx").
		return binary.BigEndian.Uint16(hmtx[(numberOfHMetrics-1)*4 : (numberOfHMetrics-1)*4+2]), nil
	}

	// OS/2 is optional for this renderer's purposes: when present with version >= 2 it carries
	// sCapHeight, a real measurement FontDescriptor.CapHeight should use; every other font here falls
	// back to the ascender (an approximation, recorded as a limitation in REPORT-EXP-b4.md rather than
	// silently presented as measured).
	if os2, err := get("OS/2"); err == nil && len(os2) >= 90 {
		if version := binary.BigEndian.Uint16(os2[0:2]); version >= 2 {
			fm.capHeight = int16(binary.BigEndian.Uint16(os2[88:90]))
		}
	}

	cmap, err := get("cmap")
	if err != nil {
		return nil, err
	}
	sub, err := bestCmapSubtable(cmap)
	if err != nil {
		return nil, err
	}

	for c := 32; c <= 126; c++ {
		g, err := cmapFormat4Lookup(sub, uint16(c))
		if err != nil {
			return nil, err
		}
		fm.glyphIndex[c-32] = g
		aw, err := advanceOf(int(g))
		if err != nil {
			return nil, err
		}
		fm.advanceWidth[c-32] = aw
	}
	return fm, nil
}

// bestCmapSubtable picks the Windows-Unicode-BMP (3,1) subtable, falling back to Unicode-platform (0,*),
// and requires it to be format 4 — the only cmap format this renderer parses (sufficient for the ASCII
// range this product ever draws).
func bestCmapSubtable(cmap []byte) ([]byte, error) {
	if len(cmap) < 4 {
		return nil, fmt.Errorf("export: sfnt: cmap table too short")
	}
	numSub := int(binary.BigEndian.Uint16(cmap[2:4]))
	type candidate struct {
		pid, eid uint16
		off      uint32
	}
	var best *candidate
	rank := func(pid, eid uint16) int {
		switch {
		case pid == 3 && eid == 1:
			return 3
		case pid == 0:
			return 2
		default:
			return 0
		}
	}
	bestRank := -1
	for i := 0; i < numSub; i++ {
		rec := cmap[4+i*8 : 4+i*8+8]
		pid := binary.BigEndian.Uint16(rec[0:2])
		eid := binary.BigEndian.Uint16(rec[2:4])
		off := binary.BigEndian.Uint32(rec[4:8])
		if int(off) >= len(cmap) || int(off)+2 > len(cmap) {
			continue
		}
		if binary.BigEndian.Uint16(cmap[off:off+2]) != 4 { // not format 4
			continue
		}
		r := rank(pid, eid)
		if r > bestRank {
			bestRank = r
			c := candidate{pid, eid, off}
			best = &c
		}
	}
	if best == nil {
		return nil, fmt.Errorf("export: sfnt: no usable format-4 cmap subtable")
	}
	return cmap[best.off:], nil
}

// cmapFormat4Lookup resolves one Unicode code point to a glyph index via a format-4 subtable (sfnt
// spec, "cmap", format 4 — segment mapping to delta values). Returns glyph 0 (.notdef) for a code point
// not covered — this renderer only ever asks for ASCII 32..126, which every Latin font covers.
func cmapFormat4Lookup(st []byte, c uint16) (uint16, error) {
	if len(st) < 14 {
		return 0, fmt.Errorf("export: sfnt: cmap format-4 subtable too short")
	}
	segCountX2 := int(binary.BigEndian.Uint16(st[6:8]))
	segCount := segCountX2 / 2
	endCodeStart := 14
	startCodeStart := endCodeStart + segCountX2 + 2 // +2: reservedPad
	idDeltaStart := startCodeStart + segCountX2
	idRangeOffsetStart := idDeltaStart + segCountX2
	need := idRangeOffsetStart + segCountX2
	if len(st) < need {
		return 0, fmt.Errorf("export: sfnt: cmap format-4 subtable truncated")
	}
	for i := 0; i < segCount; i++ {
		end := binary.BigEndian.Uint16(st[endCodeStart+2*i:])
		if c > end {
			continue
		}
		start := binary.BigEndian.Uint16(st[startCodeStart+2*i:])
		if c < start {
			return 0, nil
		}
		idDelta := int16(binary.BigEndian.Uint16(st[idDeltaStart+2*i:]))
		idRangeOffset := binary.BigEndian.Uint16(st[idRangeOffsetStart+2*i:])
		if idRangeOffset == 0 {
			return uint16(int32(c) + int32(idDelta)), nil
		}
		addr := idRangeOffsetStart + 2*i + int(idRangeOffset) + 2*int(c-start)
		if addr+2 > len(st) {
			return 0, fmt.Errorf("export: sfnt: cmap format-4 glyphIdArray index out of range")
		}
		g := binary.BigEndian.Uint16(st[addr:])
		if g == 0 {
			return 0, nil
		}
		return uint16(int32(g) + int32(idDelta)), nil
	}
	return 0, nil
}

// scale1000 converts a value expressed in the font's own unitsPerEm space to PDF's 1000-unit glyph
// space (ISO 32000-1 §9.2.4: "glyph space" for simple-font Widths is always 1000 units per em),
// rounding to the nearest integer. head/hhea/OS/2 metrics (yMin, descender, ...) are routinely
// negative, so the rounding offset is applied symmetrically rather than just added to the numerator —
// a plain "(v*1000+half)/den" truncates negative quotients toward zero and is off by one unit on
// roughly half of all negative inputs.
func scale1000(v int, unitsPerEm uint16) int {
	num := int64(v) * 1000
	den := int64(unitsPerEm)
	if num >= 0 {
		return int((num + den/2) / den)
	}
	return -int((-num + den/2) / den)
}
