package mediaprobe

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"

	"neatmedia/internal/parser"
)

// ProbeFile inspects an MKV/WebM or MP4/M4V/MOV container header in pure Go
// to extract real resolution, video codec, audio codec, and HDR metadata.
func ProbeFile(path string) parser.MediaInfo {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mkv", ".webm":
		return probeMKV(path)
	case ".mp4", ".m4v", ".mov":
		return probeMP4(path)
	default:
		return parser.MediaInfo{}
	}
}

// Resolve returns filename-parsed media info directly when resolution, video codec,
// and audio codec are already present, avoiding disk header reads; otherwise it probes
// the container header and merges missing fields.
func Resolve(path string, fromName parser.MediaInfo) parser.MediaInfo {
	if fromName.Resolution != "" && fromName.VideoCodec != "" && fromName.AudioCodec != "" {
		return fromName
	}
	return Merge(fromName, ProbeFile(path))
}

// Merge combines probed container metadata with filename-parsed tags.
// Probed container facts fill in missing fields and provide ground truth
// for resolution/codecs, while preserving richer filename tags like Atmos/Source.
func Merge(fromName parser.MediaInfo, probed parser.MediaInfo) parser.MediaInfo {
	out := fromName
	if probed.Resolution != "" {
		out.Resolution = probed.Resolution
	}
	if probed.VideoCodec != "" {
		out.VideoCodec = probed.VideoCodec
	}
	if probed.AudioCodec != "" {
		if out.AudioCodec == "" {
			out.AudioCodec = probed.AudioCodec
		} else if !strings.Contains(strings.ToLower(out.AudioCodec), strings.ToLower(probed.AudioCodec)) {
			// Prefer probed codec if filename didn't already carry a more specific variant (e.g. TrueHD Atmos / DTS-HD MA)
			out.AudioCodec = probed.AudioCodec
		}
	}
	if out.HDR == "" && probed.HDR != "" {
		out.HDR = probed.HDR
	}
	return out
}

func resolutionFromDims(w, h int) string {
	if w >= 3600 || h >= 2000 {
		return "2160p"
	}
	if w >= 1800 || h >= 1000 {
		return "1080p"
	}
	if w >= 1200 || h >= 680 {
		return "720p"
	}
	if w > 0 || h > 0 {
		return "480p"
	}
	return ""
}

// ==================== MKV / EBML PARSER ====================

func probeMKV(path string) parser.MediaInfo {
	f, err := os.Open(path)
	if err != nil {
		return parser.MediaInfo{}
	}
	defer f.Close()

	// Read up to 2MB from the start; Matroska Tracks element is almost always in the first 64KB-512KB.
	buf := make([]byte, 2*1024*1024)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return parser.MediaInfo{}
	}
	info := parseMKVBytes(buf[:n])
	if info.VideoCodec != "" || info.AudioCodec != "" || info.Resolution != "" {
		return info
	}

	// Fallback: some muxers place the Tracks element near the end of the MKV file.
	fi, err := f.Stat()
	if err == nil && fi.Size() > int64(n) {
		tailSize := int64(512 * 1024)
		start := fi.Size() - tailSize
		if start < 0 {
			start = 0
		}
		if _, err := f.Seek(start, io.SeekStart); err == nil {
			tail := make([]byte, fi.Size()-start)
			tn, _ := io.ReadFull(f, tail)
			if tn > 0 {
				return parseMKVBytes(tail[:tn])
			}
		}
	}
	return info
}

func parseMKVBytes(data []byte) parser.MediaInfo {
	// Locate the Matroska Tracks element ID: 0x16 0x54 0xAE 0x6B
	tracksTag := []byte{0x16, 0x54, 0xAE, 0x6B}
	idx := bytes.Index(data, tracksTag)
	if idx < 0 {
		return parser.MediaInfo{}
	}
	pos := idx + 4
	tracksSize, n := readEBMLSize(data[pos:])
	if n == 0 {
		return parser.MediaInfo{}
	}
	pos += n
	end := pos + int(tracksSize)
	if end > len(data) || end < pos {
		end = len(data)
	}
	tracksData := data[pos:end]

	var info parser.MediaInfo
	for cur := 0; cur < len(tracksData); {
		id, idLen := readEBMLID(tracksData[cur:])
		if idLen == 0 {
			break
		}
		cur += idLen
		sz, szLen := readEBMLSize(tracksData[cur:])
		if szLen == 0 {
			break
		}
		cur += szLen
		elemEnd := cur + int(sz)
		if elemEnd > len(tracksData) || elemEnd < cur {
			elemEnd = len(tracksData)
		}
		if id == 0xAE { // TrackEntry
			parseMKVTrackEntry(tracksData[cur:elemEnd], &info)
		}
		cur = elemEnd
	}
	return info
}

func parseMKVTrackEntry(entry []byte, info *parser.MediaInfo) {
	var trackType uint64
	var codecID string
	var width, height int
	var transfer uint64

	for cur := 0; cur < len(entry); {
		id, idLen := readEBMLID(entry[cur:])
		if idLen == 0 {
			break
		}
		cur += idLen
		sz, szLen := readEBMLSize(entry[cur:])
		if szLen == 0 {
			break
		}
		cur += szLen
		elemEnd := cur + int(sz)
		if elemEnd > len(entry) || elemEnd < cur {
			elemEnd = len(entry)
		}
		payload := entry[cur:elemEnd]
		switch id {
		case 0x83: // TrackType (1=video, 2=audio)
			trackType = readEBMLUint(payload)
		case 0x86: // CodecID
			codecID = strings.TrimRight(string(payload), "\x00")
		case 0xE0: // Video settings
			width, height, transfer = parseMKVVideo(payload)
		}
		cur = elemEnd
	}

	switch trackType {
	case 1: // Video
		if info.VideoCodec == "" {
			info.VideoCodec = mapMKVVideoCodec(codecID)
		}
		if info.Resolution == "" {
			info.Resolution = resolutionFromDims(width, height)
		}
		if info.HDR == "" {
			switch transfer {
			case 16:
				info.HDR = "HDR"
			case 18:
				info.HDR = "HLG"
			}
		}
	case 2: // Audio
		if info.AudioCodec == "" {
			info.AudioCodec = mapMKVAudioCodec(codecID)
		}
	}
}

func parseMKVVideo(video []byte) (int, int, uint64) {
	var w, h int
	var transfer uint64
	for cur := 0; cur < len(video); {
		id, idLen := readEBMLID(video[cur:])
		if idLen == 0 {
			break
		}
		cur += idLen
		sz, szLen := readEBMLSize(video[cur:])
		if szLen == 0 {
			break
		}
		cur += szLen
		elemEnd := cur + int(sz)
		if elemEnd > len(video) || elemEnd < cur {
			elemEnd = len(video)
		}
		payload := video[cur:elemEnd]
		switch id {
		case 0xB0: // PixelWidth
			w = int(readEBMLUint(payload))
		case 0xBA: // PixelHeight
			h = int(readEBMLUint(payload))
		case 0x55B0: // Colour
			for c := 0; c < len(payload); {
				cid, cidLen := readEBMLID(payload[c:])
				if cidLen == 0 {
					break
				}
				c += cidLen
				csz, cszLen := readEBMLSize(payload[c:])
				if cszLen == 0 {
					break
				}
				c += cszLen
				cend := c + int(csz)
				if cend > len(payload) || cend < c {
					cend = len(payload)
				}
				if cid == 0x55BA { // TransferCharacteristics
					transfer = readEBMLUint(payload[c:cend])
				}
				c = cend
			}
		}
		cur = elemEnd
	}
	return w, h, transfer
}

func readEBMLID(b []byte) (uint32, int) {
	if len(b) == 0 || b[0] == 0 {
		return 0, 0
	}
	first := b[0]
	var length int
	switch {
	case first&0x80 != 0:
		length = 1
	case first&0x40 != 0:
		length = 2
	case first&0x20 != 0:
		length = 3
	case first&0x10 != 0:
		length = 4
	default:
		return 0, 0
	}
	if len(b) < length {
		return 0, 0
	}
	var id uint32
	for i := 0; i < length; i++ {
		id = (id << 8) | uint32(b[i])
	}
	return id, length
}

func readEBMLSize(b []byte) (uint64, int) {
	if len(b) == 0 || b[0] == 0 {
		return 0, 0
	}
	first := b[0]
	mask := byte(0x80)
	length := 1
	for length <= 8 && (first&mask) == 0 {
		mask >>= 1
		length++
	}
	if length > 8 || len(b) < length {
		return 0, 0
	}
	val := uint64(first &^ mask)
	for i := 1; i < length; i++ {
		val = (val << 8) | uint64(b[i])
	}
	return val, length
}

func readEBMLUint(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = (v << 8) | uint64(x)
	}
	return v
}

func mapMKVVideoCodec(id string) string {
	u := strings.ToUpper(id)
	switch {
	case strings.Contains(u, "HEVC"), strings.Contains(u, "H265"):
		return "HEVC"
	case strings.Contains(u, "AVC"), strings.Contains(u, "H264"):
		return "H264"
	case strings.Contains(u, "AV1"):
		return "AV1"
	case strings.Contains(u, "VP9"):
		return "VP9"
	case strings.Contains(u, "VP8"):
		return "VP8"
	case strings.Contains(u, "MPEG2"):
		return "MPEG2"
	case strings.Contains(u, "MPEG4"):
		return "MPEG4"
	default:
		return ""
	}
}

func mapMKVAudioCodec(id string) string {
	u := strings.ToUpper(id)
	switch {
	case strings.Contains(u, "TRUEHD"):
		return "TrueHD"
	case strings.Contains(u, "EAC3"):
		return "EAC3"
	case strings.Contains(u, "AC3"):
		return "AC3"
	case strings.Contains(u, "DTS"):
		return "DTS"
	case strings.Contains(u, "AAC"):
		return "AAC"
	case strings.Contains(u, "FLAC"):
		return "FLAC"
	case strings.Contains(u, "OPUS"):
		return "Opus"
	case strings.Contains(u, "PCM"):
		return "PCM"
	case strings.Contains(u, "MPEG/L3"):
		return "MP3"
	default:
		return ""
	}
}

// ==================== MP4 / ISO BMFF PARSER ====================

func probeMP4(path string) parser.MediaInfo {
	f, err := os.Open(path)
	if err != nil {
		return parser.MediaInfo{}
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return parser.MediaInfo{}
	}
	fileSize := fi.Size()

	var offset int64
	var hdr [16]byte
	for offset+8 <= fileSize {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			break
		}
		if _, err := io.ReadFull(f, hdr[:8]); err != nil {
			break
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr[0:4]))
		boxType := string(hdr[4:8])
		hdrLen := int64(8)

		if boxSize == 1 {
			if _, err := io.ReadFull(f, hdr[8:16]); err != nil {
				break
			}
			boxSize = int64(binary.BigEndian.Uint64(hdr[8:16]))
			hdrLen = 16
		} else if boxSize == 0 {
			boxSize = fileSize - offset
		}
		if boxSize < hdrLen {
			break
		}

		if boxType == "moov" {
			payloadSize := boxSize - hdrLen
			// Cap moov read at 16MB to stay lightweight.
			if payloadSize > 16*1024*1024 {
				payloadSize = 16 * 1024 * 1024
			}
			moov := make([]byte, payloadSize)
			if _, err := io.ReadFull(f, moov); err == nil {
				return parseMP4Moov(moov)
			}
			break
		}
		offset += boxSize
	}
	return parser.MediaInfo{}
}

func parseMP4Moov(moov []byte) parser.MediaInfo {
	var info parser.MediaInfo
	walkMP4Boxes(moov, func(boxType string, payload []byte) {
		if boxType == "trak" {
			parseMP4Trak(payload, &info)
		}
	})
	return info
}

func parseMP4Trak(trak []byte, info *parser.MediaInfo) {
	var handler string
	var fourcc string
	var width, height int

	walkMP4Boxes(trak, func(boxType string, payload []byte) {
		if boxType == "mdia" {
			walkMP4Boxes(payload, func(t2 string, p2 []byte) {
				switch t2 {
				case "hdlr":
					if len(p2) >= 12 {
						handler = string(p2[8:12])
					}
				case "minf":
					walkMP4Boxes(p2, func(t3 string, p3 []byte) {
						if t3 == "stbl" {
							walkMP4Boxes(p3, func(t4 string, p4 []byte) {
								if t4 == "stsd" && len(p4) >= 16 {
									// FullBox: 4 bytes version/flags + 4 bytes entry count
									// First SampleEntry starts at byte 8: 4 bytes size + 4 bytes format fourcc
									fourcc = string(p4[12:16])
									// VisualSampleEntry has width/height at +24/+26 from entry start (i.e. 8+24=32, 8+26=34)
									if len(p4) >= 36 {
										width = int(binary.BigEndian.Uint16(p4[32:34]))
										height = int(binary.BigEndian.Uint16(p4[34:36]))
									}
								}
							})
						}
					})
				}
			})
		}
	})

	switch handler {
	case "vide":
		if info.VideoCodec == "" {
			codec, hdr := mapMP4VideoFourCC(fourcc)
			info.VideoCodec = codec
			if info.HDR == "" && hdr != "" {
				info.HDR = hdr
			}
		}
		if info.Resolution == "" && width > 0 && height > 0 {
			info.Resolution = resolutionFromDims(width, height)
		}
	case "soun":
		if info.AudioCodec == "" {
			info.AudioCodec = mapMP4AudioFourCC(fourcc)
		}
	}
}

func walkMP4Boxes(data []byte, fn func(boxType string, payload []byte)) {
	for pos := 0; pos+8 <= len(data); {
		sz := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		boxType := string(data[pos+4 : pos+8])
		hdrLen := 8
		if sz == 1 {
			if pos+16 > len(data) {
				break
			}
			sz = int(binary.BigEndian.Uint64(data[pos+8 : pos+16]))
			hdrLen = 16
		} else if sz == 0 {
			sz = len(data) - pos
		}
		if sz < hdrLen || pos+sz > len(data) {
			break
		}
		fn(boxType, data[pos+hdrLen:pos+sz])
		pos += sz
	}
}

func mapMP4VideoFourCC(f string) (string, string) {
	switch strings.ToLower(f) {
	case "dvh1", "dvhe":
		return "HEVC", "DV"
	case "hvc1", "hev1":
		return "HEVC", ""
	case "avc1", "avc3":
		return "H264", ""
	case "av01":
		return "AV1", ""
	case "vp09":
		return "VP9", ""
	case "mp4v":
		return "MPEG4", ""
	default:
		return "", ""
	}
}

func mapMP4AudioFourCC(f string) string {
	switch strings.ToLower(f) {
	case "mp4a":
		return "AAC"
	case "ec-3":
		return "EAC3"
	case "ac-3":
		return "AC3"
	case "mlpa":
		return "TrueHD"
	case "dtsc", "dtsh", "dtsl", "dtse":
		return "DTS"
	case "flac":
		return "FLAC"
	case "opus":
		return "Opus"
	default:
		return ""
	}
}
