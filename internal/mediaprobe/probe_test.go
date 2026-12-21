package mediaprobe

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"neatmedia/internal/parser"
)

func mkvElem(id []byte, payload []byte) []byte {
	var buf bytes.Buffer
	buf.Write(id)
	n := len(payload)
	if n < 127 {
		buf.WriteByte(byte(0x80 | n))
	} else {
		buf.WriteByte(byte(0x40 | (n >> 8)))
		buf.WriteByte(byte(n & 0xFF))
	}
	buf.Write(payload)
	return buf.Bytes()
}

func TestProbeMKVHeader(t *testing.T) {
	// Build minimal valid Matroska Tracks element: 1 HEVC 3840x2160 video + 1 EAC3 audio.
	var vid bytes.Buffer
	vid.Write(mkvElem([]byte{0xB0}, []byte{0x0F, 0x00})) // PixelWidth = 3840
	vid.Write(mkvElem([]byte{0xBA}, []byte{0x08, 0x70})) // PixelHeight = 2160

	var vTrack bytes.Buffer
	vTrack.Write(mkvElem([]byte{0x83}, []byte{0x01})) // Video
	vTrack.Write(mkvElem([]byte{0x86}, []byte("V_MPEGH/ISO/HEVC")))
	vTrack.Write(mkvElem([]byte{0xE0}, vid.Bytes()))

	var aTrack bytes.Buffer
	aTrack.Write(mkvElem([]byte{0x83}, []byte{0x02})) // Audio
	aTrack.Write(mkvElem([]byte{0x86}, []byte("A_EAC3")))

	var tracksBody bytes.Buffer
	tracksBody.Write(mkvElem([]byte{0xAE}, vTrack.Bytes()))
	tracksBody.Write(mkvElem([]byte{0xAE}, aTrack.Bytes()))

	data := mkvElem([]byte{0x16, 0x54, 0xAE, 0x6B}, tracksBody.Bytes())
	tmp := filepath.Join(t.TempDir(), "01.mkv")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		t.Fatal(err)
	}

	got := ProbeFile(tmp)
	if got.Resolution != "2160p" || got.VideoCodec != "HEVC" || got.AudioCodec != "EAC3" {
		t.Fatalf("ProbeFile(mkv) = %+v, want 2160p/HEVC/EAC3", got)
	}
}

func mp4Box(boxType string, payload []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, uint32(8+len(payload)))
	buf.WriteString(boxType)
	buf.Write(payload)
	return buf.Bytes()
}

func TestProbeMP4Header(t *testing.T) {
	// Video stsd with avc1 + 1920x1080
	vStsd := make([]byte, 40)
	binary.BigEndian.PutUint32(vStsd[4:8], 1)
	binary.BigEndian.PutUint32(vStsd[8:12], 32)
	copy(vStsd[12:16], "avc1")
	binary.BigEndian.PutUint16(vStsd[32:34], 1920)
	binary.BigEndian.PutUint16(vStsd[34:36], 1080)

	vHdlr := make([]byte, 16)
	copy(vHdlr[8:12], "vide")
	vMdia := append(mp4Box("hdlr", vHdlr), mp4Box("minf", mp4Box("stbl", mp4Box("stsd", vStsd)))...)

	// Audio stsd with mp4a
	aStsd := make([]byte, 24)
	binary.BigEndian.PutUint32(aStsd[4:8], 1)
	binary.BigEndian.PutUint32(aStsd[8:12], 16)
	copy(aStsd[12:16], "mp4a")

	aHdlr := make([]byte, 16)
	copy(aHdlr[8:12], "soun")
	aMdia := append(mp4Box("hdlr", aHdlr), mp4Box("minf", mp4Box("stbl", mp4Box("stsd", aStsd)))...)

	moov := mp4Box("moov", append(mp4Box("trak", mp4Box("mdia", vMdia)), mp4Box("trak", mp4Box("mdia", aMdia))...))
	tmp := filepath.Join(t.TempDir(), "02.mp4")
	if err := os.WriteFile(tmp, moov, 0o644); err != nil {
		t.Fatal(err)
	}

	got := ProbeFile(tmp)
	if got.Resolution != "1080p" || got.VideoCodec != "H264" || got.AudioCodec != "AAC" {
		t.Fatalf("ProbeFile(mp4) = %+v, want 1080p/H264/AAC", got)
	}

	merged := Merge(parser.MediaInfo{AudioCodec: "TrueHD Atmos", Source: "BluRay"}, parser.MediaInfo{Resolution: "2160p", VideoCodec: "HEVC", AudioCodec: "TrueHD"})
	if merged.AudioCodec != "TrueHD Atmos" || merged.Source != "BluRay" || merged.Resolution != "2160p" {
		t.Fatalf("Merge mismatch: %+v", merged)
	}

	// When filename already has resolution + videoCodec + audioCodec, Resolve skips probing the file.
	complete := parser.MediaInfo{Resolution: "720p", VideoCodec: "H264", AudioCodec: "AC3"}
	resolved := Resolve(tmp, complete)
	if resolved != complete {
		t.Fatalf("expected Resolve to skip probing when complete, got %+v", resolved)
	}
}
