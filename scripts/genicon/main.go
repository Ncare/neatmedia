package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

func renderIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ss := 4 // 4x4 supersampling for crisp anti-aliased edges
	invSS := 1.0 / float64(ss)
	invTotal := 1.0 / float64(ss*ss)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					// Normalized coordinates in [-1, 1]
					u := ((float64(px)+(float64(sx)+0.5)*invSS)/float64(size))*2.0 - 1.0
					v := ((float64(py)+(float64(sy)+0.5)*invSS)/float64(size))*2.0 - 1.0
					r, g, b, a := samplePixel(u, v)
					rSum += r * a
					gSum += g * a
					bSum += b * a
					aSum += a
				}
			}
			alpha := aSum * invTotal
			if alpha <= 0.0001 {
				continue
			}
			r := clampByte((rSum / aSum) * 255.0)
			g := clampByte((gSum / aSum) * 255.0)
			b := clampByte((bSum / aSum) * 255.0)
			a := clampByte(alpha * 255.0)
			img.SetNRGBA(px, py, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func samplePixel(u, v float64) (float64, float64, float64, float64) {
	// Outer squircle (superellipse n=4.5, radius 0.90)
	dOuter := math.Pow(math.Abs(u)/0.90, 4.5) + math.Pow(math.Abs(v)/0.90, 4.5)
	if dOuter > 1.0 {
		return 0, 0, 0, 0
	}

	// Diagonal gradient: deep indigo (#4338ca) -> vibrant violet (#7c3aed) -> rose (#ec4899)
	t := clamp01((u+v)*0.36 + 0.5)
	var bgR, bgG, bgB float64
	if t < 0.55 {
		k := t / 0.55
		bgR = lerp(0.26, 0.48, k)
		bgG = lerp(0.22, 0.23, k)
		bgB = lerp(0.84, 0.93, k)
	} else {
		k := (t - 0.55) / 0.45
		bgR = lerp(0.48, 0.92, k)
		bgG = lerp(0.23, 0.28, k)
		bgB = lerp(0.93, 0.60, k)
	}

	// Soft top-left specular glow
	glow := math.Exp(-((u+0.35)*(u+0.35) + (v+0.45)*(v+0.45)) * 2.2)
	bgR = clamp01(bgR + glow*0.16)
	bgG = clamp01(bgG + glow*0.16)
	bgB = clamp01(bgB + glow*0.20)

	// Subtle inner border ring
	if dOuter > 0.87 {
		bgR = clamp01(bgR + 0.12)
		bgG = clamp01(bgG + 0.12)
		bgB = clamp01(bgB + 0.14)
	}

	// Draw cinema film-frame glyph in white
	// Outer film frame box: |u| <= 0.56, |v| <= 0.44 with rounded corners
	inFrame := roundedRect(u, v, 0.56, 0.44, 0.11)
	inInner := roundedRect(u, v, 0.47, 0.35, 0.05)

	isGlyph := false
	if inFrame && !inInner {
		isGlyph = true
	}

	// Side sprocket divider bars at u = ±0.31
	if inInner && (math.Abs(math.Abs(u)-0.31) < 0.032) {
		isGlyph = true
	}
	// Sprocket horizontal ticks on left & right rails (0.31 < |u| < 0.47)
	if inInner && math.Abs(u) > 0.31 && math.Abs(u) < 0.47 {
		if math.Abs(v) < 0.03 || math.Abs(math.Abs(v)-0.19) < 0.03 {
			isGlyph = true
		}
	}

	// Center crisp play triangle inside the middle cinema screen (|u| < 0.24)
	if pointInTriangle(u, v, -0.10, -0.16, -0.10, 0.16, 0.15, 0.0) {
		isGlyph = true
	}

	if isGlyph {
		return 0.98, 0.99, 1.0, 1.0
	}

	// Subtle dark translucent cinema screen tint inside the center frame
	if inInner && math.Abs(u) < 0.28 {
		return bgR * 0.72, bgG * 0.72, bgB * 0.76, 1.0
	}

	return bgR, bgG, bgB, 1.0
}

func roundedRect(x, y, hw, hh, r float64) bool {
	qx := math.Abs(x) - (hw - r)
	qy := math.Abs(y) - (hh - r)
	dx := math.Max(qx, 0)
	dy := math.Max(qy, 0)
	return dx*dx+dy*dy <= r*r
}

func pointInTriangle(px, py, ax, ay, bx, by, cx, cy float64) bool {
	s1 := (px-bx)*(ay-by) - (ax-bx)*(py-by)
	s2 := (px-cx)*(by-cy) - (bx-cx)*(py-cy)
	s3 := (px-ax)*(cy-ay) - (cx-ax)*(py-ay)
	hasNeg := (s1 < 0) || (s2 < 0) || (s3 < 0)
	hasPos := (s1 > 0) || (s2 > 0) || (s3 > 0)
	return !(hasNeg && hasPos)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

type icoEntry struct {
	size int
	data []byte
}

func buildICO(entries []icoEntry) []byte {
	var buf bytes.Buffer
	// ICONDIR
	binary.Write(&buf, binary.LittleEndian, uint16(0))            // reserved
	binary.Write(&buf, binary.LittleEndian, uint16(1))            // type = ICO
	binary.Write(&buf, binary.LittleEndian, uint16(len(entries))) // count

	offset := uint32(6 + 16*len(entries))
	for _, e := range entries {
		dim := uint8(e.size)
		if e.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)                                      // width
		buf.WriteByte(dim)                                      // height
		buf.WriteByte(0)                                        // color count
		buf.WriteByte(0)                                        // reserved
		binary.Write(&buf, binary.LittleEndian, uint16(1))      // planes
		binary.Write(&buf, binary.LittleEndian, uint16(32))     // bpp
		binary.Write(&buf, binary.LittleEndian, uint32(len(e.data)))
		binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(e.data))
	}
	for _, e := range entries {
		buf.Write(e.data)
	}
	return buf.Bytes()
}

// buildWindowsAMD64Syso builds a minimal valid COFF x64 object (.syso) containing
// a .rsrc section with RT_ICON (3) entries and an RT_GROUP_ICON (14) entry (ID 1).
func buildWindowsAMD64Syso(entries []icoEntry) []byte {
	// Build GRPICONDIR data
	var grp bytes.Buffer
	binary.Write(&grp, binary.LittleEndian, uint16(0))
	binary.Write(&grp, binary.LittleEndian, uint16(1))
	binary.Write(&grp, binary.LittleEndian, uint16(len(entries)))
	for i, e := range entries {
		dim := uint8(e.size)
		if e.size >= 256 {
			dim = 0
		}
		grp.WriteByte(dim)
		grp.WriteByte(dim)
		grp.WriteByte(0)
		grp.WriteByte(0)
		binary.Write(&grp, binary.LittleEndian, uint16(1))
		binary.Write(&grp, binary.LittleEndian, uint16(32))
		binary.Write(&grp, binary.LittleEndian, uint32(len(e.data)))
		binary.Write(&grp, binary.LittleEndian, uint16(i+1)) // nID matches RT_ICON ID
	}
	grpData := grp.Bytes()

	// Layout .rsrc section:
	// Level 1 (Root): 2 type entries (RT_ICON=3, RT_GROUP_ICON=14)
	// Level 2 (Names/IDs):
	//   - for RT_ICON: N entries (IDs 1..N)
	//   - for RT_GROUP_ICON: 1 entry (ID 1)
	// Level 3 (Languages): (N + 1) tables, each with 1 entry (lang 0x0409)
	// Data Entries: (N + 1) IMAGE_RESOURCE_DATA_ENTRY structs (16 bytes each)
	// Raw Data: N icon PNG blobs + 1 grpData blob (4-byte aligned)

	n := len(entries)
	const dirHdr = 16
	const dirEnt = 8
	const dataEntSize = 16

	rootSize := dirHdr + 2*dirEnt
	l2IconOff := rootSize
	l2IconSize := dirHdr + n*dirEnt
	l2GrpOff := l2IconOff + l2IconSize
	l2GrpSize := dirHdr + 1*dirEnt

	l3Start := l2GrpOff + l2GrpSize
	l3TableSize := dirHdr + 1*dirEnt
	dataEntStart := l3Start + (n+1)*l3TableSize
	rawDataStart := dataEntStart + (n+1)*dataEntSize

	// Precompute raw data offsets (relative to start of .rsrc section)
	rawOffsets := make([]uint32, n+1)
	rawSizes := make([]uint32, n+1)
	cur := uint32(rawDataStart)
	for i, e := range entries {
		rawOffsets[i] = cur
		rawSizes[i] = uint32(len(e.data))
		cur = align4(cur + uint32(len(e.data)))
	}
	rawOffsets[n] = cur
	rawSizes[n] = uint32(len(grpData))
	cur = align4(cur + uint32(len(grpData)))
	rsrcSize := cur

	var rsrc bytes.Buffer
	writeDirHdr := func(idCount uint16) {
		binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // Characteristics
		binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // TimeDateStamp
		binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MajorVersion
		binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MinorVersion
		binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // NumberOfNamedEntries
		binary.Write(&rsrc, binary.LittleEndian, idCount)   // NumberOfIdEntries
	}
	writeDirEnt := func(id uint32, off uint32, isSubdir bool) {
		binary.Write(&rsrc, binary.LittleEndian, id)
		if isSubdir {
			off |= 0x80000000
		}
		binary.Write(&rsrc, binary.LittleEndian, off)
	}

	// Level 1: Root
	writeDirHdr(2)
	writeDirEnt(3, uint32(l2IconOff), true) // RT_ICON
	writeDirEnt(14, uint32(l2GrpOff), true) // RT_GROUP_ICON

	// Level 2: RT_ICON IDs 1..N
	writeDirHdr(uint16(n))
	for i := 0; i < n; i++ {
		writeDirEnt(uint32(i+1), uint32(l3Start+i*l3TableSize), true)
	}

	// Level 2: RT_GROUP_ICON ID 1
	writeDirHdr(1)
	writeDirEnt(1, uint32(l3Start+n*l3TableSize), true)

	// Level 3: Languages (0x0409 = en-US) -> Data Entries
	for i := 0; i < n+1; i++ {
		writeDirHdr(1)
		writeDirEnt(0x0409, uint32(dataEntStart+i*dataEntSize), false)
	}

	// Data Entries (IMAGE_RESOURCE_DATA_ENTRY) + remember relocation offsets
	relocOffsets := make([]uint32, n+1)
	for i := 0; i < n+1; i++ {
		relocOffsets[i] = uint32(rsrc.Len())
		binary.Write(&rsrc, binary.LittleEndian, rawOffsets[i]) // OffsetToData (relocated via IMAGE_REL_AMD64_ADDR32NB)
		binary.Write(&rsrc, binary.LittleEndian, rawSizes[i])   // Size
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))     // CodePage
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))     // Reserved
	}

	// Raw Data Blobs
	for _, e := range entries {
		rsrc.Write(e.data)
		padTo4(&rsrc)
	}
	rsrc.Write(grpData)
	padTo4(&rsrc)

	if uint32(rsrc.Len()) != rsrcSize {
		log.Fatalf("rsrc size mismatch: %d != %d", rsrc.Len(), rsrcSize)
	}

	// Build COFF x64 file:
	// - COFF Header (20 bytes)
	// - Section Header ".rsrc" (40 bytes)
	// - .rsrc raw data
	// - Relocations ((n+1) * 10 bytes)
	// - Symbol table (1 symbol: ".rsrc", 18 bytes)
	// - String table (4 bytes: size=4)
	const coffHdrSize = 20
	const secHdrSize = 40
	rsrcFileOff := uint32(coffHdrSize + secHdrSize)
	relocFileOff := rsrcFileOff + rsrcSize
	symTableOff := relocFileOff + uint32((n+1)*10)

	var out bytes.Buffer
	// COFF Header
	binary.Write(&out, binary.LittleEndian, uint16(0x8664)) // Machine = IMAGE_FILE_MACHINE_AMD64
	binary.Write(&out, binary.LittleEndian, uint16(1))      // NumberOfSections
	binary.Write(&out, binary.LittleEndian, uint32(0))      // TimeDateStamp
	binary.Write(&out, binary.LittleEndian, symTableOff)    // PointerToSymbolTable
	binary.Write(&out, binary.LittleEndian, uint32(1))      // NumberOfSymbols
	binary.Write(&out, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	binary.Write(&out, binary.LittleEndian, uint16(0))      // Characteristics

	// Section Header ".rsrc"
	var secName [8]byte
	copy(secName[:], ".rsrc")
	out.Write(secName[:])
	binary.Write(&out, binary.LittleEndian, uint32(0))          // VirtualSize
	binary.Write(&out, binary.LittleEndian, uint32(0))          // VirtualAddress
	binary.Write(&out, binary.LittleEndian, rsrcSize)           // SizeOfRawData
	binary.Write(&out, binary.LittleEndian, rsrcFileOff)        // PointerToRawData
	binary.Write(&out, binary.LittleEndian, relocFileOff)       // PointerToRelocations
	binary.Write(&out, binary.LittleEndian, uint32(0))          // PointerToLinenumbers
	binary.Write(&out, binary.LittleEndian, uint16(n+1))        // NumberOfRelocations
	binary.Write(&out, binary.LittleEndian, uint16(0))          // NumberOfLinenumbers
	binary.Write(&out, binary.LittleEndian, uint32(0x40000040)) // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ

	// Section Raw Data
	out.Write(rsrc.Bytes())

	// Relocations (IMAGE_REL_AMD64_ADDR32NB = 3, SymbolTableIndex = 0)
	for _, rOff := range relocOffsets {
		binary.Write(&out, binary.LittleEndian, rOff)
		binary.Write(&out, binary.LittleEndian, uint32(0))
		binary.Write(&out, binary.LittleEndian, uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}

	// Symbol Table: 1 section symbol ".rsrc"
	out.Write(secName[:])
	binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	out.WriteByte(3)                                   // StorageClass = IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                                   // NumberOfAuxSymbols

	// String Table (empty: 4-byte length = 4)
	binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes()
}

func align4(v uint32) uint32 {
	if rem := v % 4; rem != 0 {
		return v + (4 - rem)
	}
	return v
}

func padTo4(buf *bytes.Buffer) {
	for buf.Len()%4 != 0 {
		buf.WriteByte(0)
	}
}

func main() {
	sizes := []int{16, 32, 48, 256}
	entries := make([]icoEntry, 0, len(sizes))
	var png256 []byte
	for _, s := range sizes {
		data := encodePNG(renderIcon(s))
		entries = append(entries, icoEntry{size: s, data: data})
		if s == 256 {
			png256 = data
		}
	}
	png64 := encodePNG(renderIcon(64))

	mustWrite := func(rel string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(rel, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}

	mustWrite("assets/icon.png", png256)
	mustWrite("assets/icon.ico", buildICO(entries))
	mustWrite("internal/server/web/favicon.png", png64)
	mustWrite("cmd/desktop/rsrc_windows_amd64.syso", buildWindowsAMD64Syso(entries))
	log.Println("Generated assets/icon.png, assets/icon.ico, favicon.png, and cmd/desktop/rsrc_windows_amd64.syso")
}
