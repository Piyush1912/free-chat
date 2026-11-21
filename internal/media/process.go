package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	_ "image/png"
	"iter"
	"slices"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	fullMax   = 1280
	thumbMax  = 320
	maxPixels = 40_000_000
	maxSide   = 12_000
	// maxDecoded caps the memory one decode may take. Pixels alone are not
	// enough: a 40 MP 16-bit PNG needs 320 MB but compresses to a few
	// hundred KB, and a progressive JPEG holds every DCT coefficient while
	// it decodes (see decodedBytes).
	maxDecoded = 160 << 20

	// Animated GIFs are kept as GIFs, never resized (that would mean
	// re-quantizing every frame). Past these limits one becomes a still.
	animMaxSide   = 1280
	animMaxFrames = 600
	animMaxPixels = 64_000_000 // summed over frames; one byte each when decoded
	animMaxBytes  = 12 << 20
)

// Processed is an upload re-encoded into every served variant. Re-encoding
// is the privacy step: EXIF (including GPS) and any payload smuggled after
// the image data are dropped because only decoded pixels are kept.
type Processed struct {
	SHA256        [32]byte
	Width, Height int
	Full, Thumb   []byte
	// Animated: Full and Thumb are the same GIF, stored under an animated key.
	Animated bool
}

// upload is what Process learns from an image's header before it decodes
// a pixel, so a decompression bomb is refused while it is still small and
// the caller can reserve the memory the decode will take.
type upload struct {
	raw    []byte
	format string
	width  int
	height int
	// decoded is the bytes the decoder will allocate.
	decoded int
}

// Process is pure: same bytes in, same bytes out.
func Process(raw []byte) (Processed, error) {
	u, err := inspect(raw)
	if err != nil {
		return Processed{}, err
	}
	return u.process()
}

// inspect reads raw's header and refuses what Process must not decode:
// formats it does not take, and images too big to hold in memory.
func inspect(raw []byte) (upload, error) {
	if err := knownUnsupported(raw); err != nil {
		return upload{}, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return upload{}, ErrInvalidType
	}
	switch format {
	case "jpeg", "png", "gif", "webp":
	default:
		return upload{}, ErrInvalidType
	}
	u := upload{raw: raw, format: format, width: cfg.Width, height: cfg.Height}
	// Check the header before decoding: a tiny file can declare a huge
	// canvas and exhaust memory (a decompression bomb).
	if u.width <= 0 || u.height <= 0 || u.width > maxSide || u.height > maxSide || u.width*u.height > maxPixels {
		return upload{}, ErrTooLarge
	}
	u.decoded = decodedBytes(cfg, format, raw)
	if u.decoded > maxDecoded {
		return upload{}, ErrTooLarge
	}
	return u, nil
}

// knownUnsupported names two formats people often pick that Process cannot
// read, or nil. HEIC (the iPhone camera's format) and moving WebP get their
// own answer: the general one lists WebP as allowed, which reads as a
// contradiction to someone whose WebP was just refused.
func knownUnsupported(raw []byte) error {
	switch {
	case isHEIC(raw):
		return ErrHEIC
	case isAnimatedWebP(raw):
		return ErrAnimatedWebP
	}
	return nil
}

// heicBrands are the ISO media "ftyp" brands of HEIF still images.
var heicBrands = []string{"heic", "heix", "heim", "heis", "hevc", "hevx", "hevm", "hevs", "mif1", "msf1"}

// isHEIC reports whether raw is a HEIF/HEIC file: an ISO media box
// "ftyp" whose major brand is a HEIF one.
func isHEIC(raw []byte) bool {
	if len(raw) < 12 || string(raw[4:8]) != "ftyp" {
		return false
	}
	return slices.Contains(heicBrands, string(raw[8:12]))
}

// isAnimatedWebP reports whether raw is an extended WebP (VP8X chunk) with
// the animation flag set. Go's WebP decoder reads only still images.
func isAnimatedWebP(raw []byte) bool {
	const animationFlag = 0x02
	return len(raw) > 20 && string(raw[0:4]) == "RIFF" && string(raw[8:16]) == "WEBPVP8X" &&
		raw[20]&animationFlag != 0
}

// process decodes u and re-encodes it into every variant.
func (u upload) process() (Processed, error) {
	if u.format == "gif" && u.width <= animMaxSide && u.height <= animMaxSide {
		if p, ok := processAnimated(u.raw); ok {
			return p, nil
		}
	}

	src, _, err := image.Decode(bytes.NewReader(u.raw))
	if err != nil {
		return Processed{}, ErrInvalidType
	}

	// Turn after shrinking: it is cheaper, and the longest side is the same
	// either way, so the size limits still hold.
	turn := 1
	if u.format == "jpeg" {
		turn = exifOrientation(u.raw)
	}
	// Both variants come from the box-shrunk copy, so the full-size decode
	// can be freed before the slow filter runs.
	near := shrinkByBox(src, fullMax)
	full := oriented(fit(near, fullMax, draw.CatmullRom), turn)
	thumb := oriented(fit(near, thumbMax, draw.ApproxBiLinear), turn)

	p := Processed{SHA256: sha256.Sum256(u.raw), Width: full.Bounds().Dx(), Height: full.Bounds().Dy()}
	for _, v := range []struct {
		img *image.RGBA
		q   int
		out *[]byte
	}{{full, 82, &p.Full}, {thumb, 75, &p.Thumb}} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, v.img, &jpeg.Options{Quality: v.q}); err != nil {
			return Processed{}, fmt.Errorf("encode %dx%d: %w", v.img.Bounds().Dx(), v.img.Bounds().Dy(), err)
		}
		*v.out = buf.Bytes()
	}
	return p, nil
}

// cost is the most memory processing u will hold at once: the decode, the
// box-shrunk copy, and the resize filter's scratch buffer. The service
// reserves it from a shared budget before it starts.
func (u upload) cost() int64 {
	cost := u.decoded + resizeBytes(u.width, u.height, fullMax)
	if u.format == "gif" {
		cost += animMaxPixels + 2*animMaxBytes
	}
	return int64(cost)
}

// processAnimated re-encodes a GIF of two or more frames. Re-encoding keeps
// only frames, palettes, delays and disposal: comments, application blocks
// and anything appended after the trailer are dropped. ok is false for a
// single frame or a GIF over the limits, which the caller turns into a still.
func processAnimated(raw []byte) (Processed, bool) {
	frames, pixels, ok := gifFrames(raw)
	if !ok || frames < 2 || frames > animMaxFrames || pixels > animMaxPixels {
		return Processed{}, false
	}
	g, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil {
		return Processed{}, false
	}
	var buf bytes.Buffer
	buf.Grow(len(raw))
	if err := gif.EncodeAll(&buf, g); err != nil || buf.Len() > animMaxBytes {
		return Processed{}, false
	}
	out := buf.Bytes()
	return Processed{
		SHA256: sha256.Sum256(raw), Width: g.Config.Width, Height: g.Config.Height,
		Full: out, Thumb: out, Animated: true,
	}, true
}

// gifFrames walks a GIF's blocks without decompressing anything, counting
// frames and their summed area, so a decompression bomb is refused before
// gif.DecodeAll allocates a byte for it. ok is false for a malformed file.
func gifFrames(raw []byte) (frames, pixels int, ok bool) {
	if len(raw) < 13 {
		return 0, 0, false
	}
	pos := 13
	if raw[10]&0x80 != 0 {
		pos += 3 << (raw[10]&7 + 1)
	}
	u16 := func(at int) int { return int(raw[at]) | int(raw[at+1])<<8 }
	// skipSubBlocks steps over a chain of length-prefixed blocks.
	skipSubBlocks := func() bool {
		for pos < len(raw) {
			n := int(raw[pos])
			pos += 1 + n
			if n == 0 {
				return true
			}
		}
		return false
	}
	for pos < len(raw) {
		switch raw[pos] {
		case 0x3B: // trailer
			return frames, pixels, true
		case 0x21: // extension: label, then sub-blocks
			pos += 2
			if !skipSubBlocks() {
				return 0, 0, false
			}
		case 0x2C: // image descriptor
			if pos+10 > len(raw) {
				return 0, 0, false
			}
			frames++
			pixels += u16(pos+5) * u16(pos+7)
			packed := raw[pos+9]
			pos += 10
			if packed&0x80 != 0 {
				pos += 3 << (packed&7 + 1)
			}
			pos++ // LZW minimum code size
			if !skipSubBlocks() {
				return 0, 0, false
			}
		default:
			return 0, 0, false
		}
	}
	// Many GIFs in the wild lack the trailer; the frames read so far stand.
	return frames, pixels, frames > 0
}

// decodedBytes is what the decoder will allocate for an image: its pixels,
// plus, for a progressive JPEG, every DCT coefficient of every component
// (4 bytes each, so 12 bytes a pixel for full-colour 4:4:4), which the
// decoder keeps until the last scan. A 500 KB progressive JPEG of 40 MP
// would otherwise take 600 MB.
func decodedBytes(cfg image.Config, format string, raw []byte) int {
	pixels := cfg.Width * cfg.Height
	n := pixels * bytesPerPixel(cfg.ColorModel)
	if format == "jpeg" {
		if f, ok := jpegFrameOf(raw); ok && f.progressive {
			n += 4 * f.coefficients(cfg.Width, cfg.Height)
		}
	}
	return n
}

// bytesPerPixel is what the decoder will allocate per pixel for a colour
// model, rounded up (JPEG's YCbCr is counted as full 4:4:4).
func bytesPerPixel(m color.Model) int {
	switch m {
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.YCbCrModel:
		return 3
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 4
}

// jpegFrame is the part of a JPEG's start-of-frame header that sets how
// much memory decoding takes.
type jpegFrame struct {
	progressive bool
	// sampling holds each component's horizontal and vertical sampling
	// factors (1 to 4), as in the SOF header.
	sampling [][2]int
}

// coefficients is how many DCT coefficients a w x h frame holds over all
// its components: one per pixel for a full-resolution component, fewer
// for subsampled chroma.
func (f jpegFrame) coefficients(w, h int) int {
	maxH, maxV := 1, 1
	for _, s := range f.sampling {
		maxH, maxV = max(maxH, s[0]), max(maxV, s[1])
	}
	n := 0
	for _, s := range f.sampling {
		n += (w*s[0]/maxH + 8) * (h*s[1]/maxV + 8) // rounded up to whole blocks
	}
	return n
}

// jpegFrameOf reads raw's start-of-frame header. ok is false when there is
// none before the image data.
func jpegFrameOf(raw []byte) (frame jpegFrame, ok bool) {
	for marker, seg := range jpegSegments(raw) {
		// SOF0-SOF15, except DHT (C4), JPG (C8) and DAC (CC).
		if marker < 0xC0 || marker > 0xCF || marker == 0xC4 || marker == 0xC8 || marker == 0xCC {
			continue
		}
		if len(seg) < 6 {
			return jpegFrame{}, false
		}
		comps := int(seg[5])
		if len(seg) < 6+3*comps {
			return jpegFrame{}, false
		}
		frame.progressive = marker == 0xC2 || marker == 0xC6 || marker == 0xCA || marker == 0xCE
		frame.sampling = make([][2]int, comps)
		for i := range comps {
			hv := seg[6+3*i+1]
			frame.sampling[i] = [2]int{max(1, int(hv>>4)), max(1, int(hv&0x0F))}
		}
		return frame, true
	}
	return jpegFrame{}, false
}

// jpegSegments yields each marker segment of a JPEG before the image data:
// the marker byte and the segment body after its length. It stops at the
// start of scan, the end of the image, or the first damaged segment.
func jpegSegments(raw []byte) iter.Seq2[byte, []byte] {
	return func(yield func(byte, []byte) bool) {
		if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
			return
		}
		for pos := 2; pos+4 <= len(raw) && raw[pos] == 0xFF; {
			marker := raw[pos+1]
			if marker == 0xDA || marker == 0xD9 { // start of scan, end of image
				return
			}
			end := pos + 2 + int(binary.BigEndian.Uint16(raw[pos+2:]))
			if end > len(raw) || end < pos+4 {
				return
			}
			if !yield(marker, raw[pos+4:end]) {
				return
			}
			pos = end
		}
	}
}

// boxFactor is the power of two shrinkByBox divides a w x h image by on
// its way to limit: the largest that keeps its longest side at least
// limit. The slow filter then shrinks by less than 2x, which keeps its
// scratch buffer (output width x input height x 32 bytes) small without
// changing how the result looks.
func boxFactor(w, h, limit int) int {
	f := 1
	for long := max(w, h); long/(2*f) >= limit; {
		f *= 2
	}
	return f
}

// resizeBytes bounds the memory shrinking a w x h image to limit takes on
// top of the decode: the box-shrunk copy and the filter's scratch.
func resizeBytes(w, h, limit int) int {
	f := boxFactor(w, h, limit)
	w, h = w/f, h/f
	return w*h*4 + 32*min(w, limit)*h
}

// shrinkByBox divides src by the power of two boxFactor picks, averaging
// each f x f block into one pixel in a single pass; leftover edge rows and
// columns are dropped. Box averaging is cheap, allocates only the output,
// and is the ideal filter for an exact power-of-two shrink. Source rows are
// converted to RGBA f at a time by draw.Draw, which has fast paths for
// every decoder's image type.
func shrinkByBox(src image.Image, limit int) image.Image {
	b := src.Bounds()
	f := boxFactor(b.Dx(), b.Dy(), limit)
	if f == 1 {
		return src
	}
	w, h := b.Dx()/f, b.Dy()/f
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	rows := image.NewRGBA(image.Rect(0, 0, b.Dx(), f))
	sums := make([]uint32, 4*w)
	half := uint32(f * f / 2) // rounds the average to nearest
	for y := range h {
		draw.Draw(rows, rows.Bounds(), src, image.Pt(b.Min.X, b.Min.Y+f*y), draw.Src)
		clear(sums)
		for r := range f {
			row := rows.Pix[r*rows.Stride:]
			for i := range 4 * w * f {
				sums[i/(4*f)*4+i%4] += uint32(row[i])
			}
		}
		out := dst.Pix[y*dst.Stride : y*dst.Stride+4*w]
		for i, sum := range sums {
			out[i] = uint8((sum + half) / uint32(f*f))
		}
	}
	return dst
}

// fit scales src so its longest side is at most limit (never upscaling),
// onto white so transparent PNG/GIF areas do not turn black in JPEG.
func fit(src image.Image, limit int, s draw.Scaler) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > limit || h > limit {
		if w >= h {
			w, h = limit, max(1, h*limit/b.Dx())
		} else {
			w, h = max(1, w*limit/b.Dy()), limit
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	s.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

// exifOrientation is a JPEG's EXIF orientation, 1 to 8, or 1 when it has
// none. Phones store pixels as the sensor saw them and tag how to turn
// them for display. Re-encoding drops the tag with the rest of EXIF, so
// the turn must be applied to the pixels, or upright photos show sideways.
func exifOrientation(raw []byte) int {
	for marker, seg := range jpegSegments(raw) {
		if marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) { // APP1
			return tiffOrientation(seg[6:])
		}
	}
	return 1
}

// tiffOrientation reads tag 0x0112 from the first IFD of an EXIF TIFF block.
func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 1
	}
	for i := range int(order.Uint16(tiff[ifd:])) {
		e := ifd + 2 + 12*i
		if e+12 > len(tiff) {
			return 1
		}
		if order.Uint16(tiff[e:]) == 0x0112 {
			if v := int(order.Uint16(tiff[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// oriented returns src turned and flipped as EXIF orientation turn says
// (2-8); 1 or an unknown value returns src as is.
func oriented(src *image.RGBA, turn int) *image.RGBA {
	if turn < 2 || turn > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if turn >= 5 { // 5-8 swap the sides
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch turn {
			case 2: // mirrored
				dx = w - 1 - x
			case 3: // upside down
				dx, dy = w-1-x, h-1-y
			case 4: // flipped
				dy = h - 1 - y
			case 5: // mirrored, then turned left
				dx, dy = y, x
			case 6: // turned right
				dx, dy = h-1-y, x
			case 7: // mirrored, then turned right
				dx, dy = h-1-y, w-1-x
			case 8: // turned left
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return dst
}
