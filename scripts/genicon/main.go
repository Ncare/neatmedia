package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

func loadAndCropSquircle(srcPath string) *image.NRGBA {
	f, err := os.Open(srcPath)
	if err != nil {
		log.Fatalf("open source icon: %v", err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		log.Fatalf("decode source icon: %v", err)
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	// Sample top-left corner as backdrop color so both light and dark studio backgrounds work cleanly.
	bgR, bgG, bgB, _ := src.At(b.Min.X+4, b.Min.Y+4).RGBA()
	bgR8, bgG8, bgB8 := int(bgR>>8), int(bgG>>8), int(bgB>>8)

	minX, minY := w, h
	maxX, maxY := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			dr := int(r>>8) - bgR8
			dg := int(g>>8) - bgG8
			db := int(bl>>8) - bgB8
			distSq := dr*dr + dg*dg + db*db
			if distSq > 3200 { // ignore soft outer drop-shadow and snap directly to tile rim
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}

	// Make a square crop centered on the detected tile.
	cx := (minX + maxX) / 2
	cy := (minY + maxY) / 2
	span := max(maxX-minX, maxY-minY)
	half := int(float64(span) * 0.502)

	cropRect := image.Rect(cx-half, cy-half, cx+half, cy+half)
	outSize := 512
	dst := image.NewNRGBA(image.Rect(0, 0, outSize, outSize))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, cropRect.Add(b.Min), xdraw.Over, nil)

	// Apply smooth anti-aliased superellipse mask matching the squircle outer edge.
	const radius = 0.962
	const power = 4.6
	const feather = 0.018

	for py := 0; py < outSize; py++ {
		v := (float64(py)+0.5)/float64(outSize)*2.0 - 1.0
		for px := 0; px < outSize; px++ {
			u := (float64(px)+0.5)/float64(outSize)*2.0 - 1.0
			d := math.Pow(math.Abs(u)/radius, power) + math.Pow(math.Abs(v)/radius, power)
			if d <= 1.0-feather {
				continue
			}
			c := dst.NRGBAAt(px, py)
			if d >= 1.0+feather {
				dst.SetNRGBA(px, py, color.NRGBA{0, 0, 0, 0})
				continue
			}
			alpha := 1.0 - (d-(1.0-feather))/(2.0*feather)
			if alpha < 0 {
				alpha = 0
			}
			c.A = uint8(float64(c.A) * alpha)
			dst.SetNRGBA(px, py, c)
		}
	}
	return dst
}

func scaleIcon(master *image.NRGBA, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), master, master.Bounds(), xdraw.Over, nil)
	return dst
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
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(len(entries)))

	offset := uint32(6 + 16*len(entries))
	for _, e := range entries {
		dim := uint8(e.size)
		if e.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		binary.Write(&buf, binary.LittleEndian, uint16(1))
		binary.Write(&buf, binary.LittleEndian, uint16(32))
		binary.Write(&buf, binary.LittleEndian, uint32(len(e.data)))
		binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(e.data))
	}
	for _, e := range entries {
		buf.Write(e.data)
	}
	return buf.Bytes()
}

func buildWindowsAMD64Syso(entries []icoEntry) []byte {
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
		binary.Write(&grp, binary.LittleEndian, uint16(i+1))
	}
	grpData := grp.Bytes()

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
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		binary.Write(&rsrc, binary.LittleEndian, idCount)
	}
	writeDirEnt := func(id uint32, off uint32, isSubdir bool) {
		binary.Write(&rsrc, binary.LittleEndian, id)
		if isSubdir {
			off |= 0x80000000
		}
		binary.Write(&rsrc, binary.LittleEndian, off)
	}

	writeDirHdr(2)
	writeDirEnt(3, uint32(l2IconOff), true)
	writeDirEnt(14, uint32(l2GrpOff), true)

	writeDirHdr(uint16(n))
	for i := 0; i < n; i++ {
		writeDirEnt(uint32(i+1), uint32(l3Start+i*l3TableSize), true)
	}

	writeDirHdr(1)
	writeDirEnt(1, uint32(l3Start+n*l3TableSize), true)

	for i := 0; i < n+1; i++ {
		writeDirHdr(1)
		writeDirEnt(0x0409, uint32(dataEntStart+i*dataEntSize), false)
	}

	relocOffsets := make([]uint32, n+1)
	for i := 0; i < n+1; i++ {
		relocOffsets[i] = uint32(rsrc.Len())
		binary.Write(&rsrc, binary.LittleEndian, rawOffsets[i])
		binary.Write(&rsrc, binary.LittleEndian, rawSizes[i])
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		binary.Write(&rsrc, binary.LittleEndian, uint32(0))
	}

	for _, e := range entries {
		rsrc.Write(e.data)
		padTo4(&rsrc)
	}
	rsrc.Write(grpData)
	padTo4(&rsrc)

	const coffHdrSize = 20
	const secHdrSize = 40
	rsrcFileOff := uint32(coffHdrSize + secHdrSize)
	relocFileOff := rsrcFileOff + rsrcSize
	symTableOff := relocFileOff + uint32((n+1)*10)

	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, uint16(0x8664))
	binary.Write(&out, binary.LittleEndian, uint16(1))
	binary.Write(&out, binary.LittleEndian, uint32(0))
	binary.Write(&out, binary.LittleEndian, symTableOff)
	binary.Write(&out, binary.LittleEndian, uint32(1))
	binary.Write(&out, binary.LittleEndian, uint16(0))
	binary.Write(&out, binary.LittleEndian, uint16(0))

	var secName [8]byte
	copy(secName[:], ".rsrc")
	out.Write(secName[:])
	binary.Write(&out, binary.LittleEndian, uint32(0))
	binary.Write(&out, binary.LittleEndian, uint32(0))
	binary.Write(&out, binary.LittleEndian, rsrcSize)
	binary.Write(&out, binary.LittleEndian, rsrcFileOff)
	binary.Write(&out, binary.LittleEndian, relocFileOff)
	binary.Write(&out, binary.LittleEndian, uint32(0))
	binary.Write(&out, binary.LittleEndian, uint16(n+1))
	binary.Write(&out, binary.LittleEndian, uint16(0))
	binary.Write(&out, binary.LittleEndian, uint32(0x40000040))

	out.Write(rsrc.Bytes())

	for _, rOff := range relocOffsets {
		binary.Write(&out, binary.LittleEndian, rOff)
		binary.Write(&out, binary.LittleEndian, uint32(0))
		binary.Write(&out, binary.LittleEndian, uint16(3))
	}

	out.Write(secName[:])
	binary.Write(&out, binary.LittleEndian, uint32(0))
	binary.Write(&out, binary.LittleEndian, int16(1))
	binary.Write(&out, binary.LittleEndian, uint16(0))
	out.WriteByte(3)
	out.WriteByte(0)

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
	srcPath := "assets/icon-source.jpg"
	if len(os.Args) > 1 {
		srcPath = os.Args[1]
	}
	master := loadAndCropSquircle(srcPath)

	sizes := []int{16, 32, 48, 256}
	entries := make([]icoEntry, 0, len(sizes))
	var png256 []byte
	for _, s := range sizes {
		data := encodePNG(scaleIcon(master, s))
		entries = append(entries, icoEntry{size: s, data: data})
		if s == 256 {
			png256 = data
		}
	}
	png64 := encodePNG(scaleIcon(master, 64))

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
	log.Println("Updated icons from", srcPath)
}
