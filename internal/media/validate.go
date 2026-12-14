package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"strconv"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxPhotoPixels = 18_000_000

func preparePhoto(data []byte, extension string) ([]byte, []byte, image.Rectangle, image.Rectangle, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if extension == ".jpg" {
		extension = ".jpeg"
	}
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") || extension != "."+format {
		return nil, nil, image.Rectangle{}, image.Rectangle{}, errors.New("Envie imagens JPEG, PNG ou WebP válidas.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || cfg.Width > maxPhotoPixels/cfg.Height {
		return nil, nil, image.Rectangle{}, image.Rectangle{}, errors.New("A foto ultrapassa o limite de 18 megapixels ou 12.000 pixels em um lado.")
	}
	img, decoded, err := image.Decode(bytes.NewReader(data))
	if err != nil || decoded != format || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return nil, nil, image.Rectangle{}, image.Rectangle{}, errors.New("Não foi possível ler a foto.")
	}
	if orientation := exifOrientation(data, format); orientation > 1 {
		img = oriented{Image: img, orientation: orientation}
	}
	full, fullSize, err := resizeJPEG(img, 1920, 87)
	if err != nil {
		return nil, nil, image.Rectangle{}, image.Rectangle{}, err
	}
	thumb, thumbSize, err := resizeJPEG(img, 640, 80)
	return full, thumb, fullSize, thumbSize, err
}

func resizeJPEG(source image.Image, maxDimension, quality int) ([]byte, image.Rectangle, error) {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	long := max(width, height)
	if long > maxDimension {
		width = max(width*maxDimension/long, 1)
		height = max(height*maxDimension/long, 1)
	}
	r := image.Rect(0, 0, width, height)
	target := image.NewRGBA(r)
	draw.Draw(target, r, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(target, r, source, bounds, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, target, &jpeg.Options{Quality: quality}); err != nil {
		return nil, r, err
	}
	return buf.Bytes(), r, nil
}

func exifOrientation(data []byte, format string) int {
	switch format {
	case "jpeg":
		for pos := 2; pos+4 <= len(data) && data[pos] == 0xff; {
			marker := data[pos+1]
			if marker == 0xff {
				pos++
				continue
			}
			if marker == 0xda || marker == 0xd9 {
				break
			}
			length := int(binary.BigEndian.Uint16(data[pos+2:]))
			end := pos + 2 + length
			if length < 2 || end > len(data) {
				break
			}
			part := data[pos+4 : end]
			if marker == 0xe1 && bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
				return tiffOrientation(part[6:])
			}
			pos = end
		}
	case "png":
		for pos := 8; pos+12 <= len(data); {
			length := uint64(binary.BigEndian.Uint32(data[pos:]))
			if length > uint64(len(data)-pos-12) {
				break
			}
			if string(data[pos+4:pos+8]) == "eXIf" {
				return tiffOrientation(data[pos+8 : pos+8+int(length)])
			}
			pos += 12 + int(length)
		}
	case "webp":
		for pos := 12; pos+8 <= len(data); {
			length := uint64(binary.LittleEndian.Uint32(data[pos+4:]))
			if length > uint64(len(data)-pos-8) {
				break
			}
			if string(data[pos:pos+4]) == "EXIF" {
				part := bytes.TrimPrefix(data[pos+8:pos+8+int(length)], []byte("Exif\x00\x00"))
				return tiffOrientation(part)
			}
			pos += 8 + int(length+(length&1))
		}
	}
	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := int64(order.Uint32(data[4:8]))
	if order.Uint16(data[2:4]) != 42 || offset < 8 || offset+2 > int64(len(data)) {
		return 1
	}
	data = data[offset:]
	count := min(int(order.Uint16(data)), (len(data)-2)/12)
	for i := range count {
		entry := data[2+i*12:][:12]
		if order.Uint16(entry) == 0x0112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			value := int(order.Uint16(entry[8:]))
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}

type oriented struct {
	image.Image
	orientation int
}

func (i oriented) Bounds() image.Rectangle {
	b := i.Image.Bounds()
	if i.orientation >= 5 {
		return image.Rect(0, 0, b.Dy(), b.Dx())
	}
	return image.Rect(0, 0, b.Dx(), b.Dy())
}

func (i oriented) At(x, y int) color.Color {
	b := i.Image.Bounds()
	switch i.orientation {
	case 2:
		x = b.Dx() - 1 - x
	case 3:
		x, y = b.Dx()-1-x, b.Dy()-1-y
	case 4:
		y = b.Dy() - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, b.Dy()-1-x
	case 7:
		x, y = b.Dx()-1-y, b.Dy()-1-x
	case 8:
		x, y = b.Dx()-1-y, x
	}
	return i.Image.At(x+b.Min.X, y+b.Min.Y)
}

func validPDF(data []byte) bool {
	const headerBytes = 8
	if len(data) < 64 || !bytes.HasPrefix(data, []byte("%PDF-")) || data[6] != '.' {
		return false
	}
	if !(data[5] == '1' && data[7] >= '0' && data[7] <= '7' || data[5] == '2' && data[7] == '0') {
		return false
	}
	end := bytes.TrimRight(data, " \r\n\t\f")
	if !bytes.HasSuffix(end, []byte("%%EOF")) {
		return false
	}
	start := len(end) - min(1024, len(end))
	xref := bytes.LastIndex(end[start:], []byte("startxref"))
	if xref < 0 {
		return false
	}
	xref += start
	fields := bytes.Fields(end[xref+9:])
	if len(fields) != 2 || string(fields[1]) != "%%EOF" {
		return false
	}
	offset, err := strconv.Atoi(string(fields[0]))
	if err != nil || offset < headerBytes || offset >= xref {
		return false
	}
	content := end[offset:xref]
	if bytes.HasPrefix(content, []byte("xref\n")) || bytes.HasPrefix(content, []byte("xref\r")) {
		return true
	}
	prefix := content[:min(len(content), 4096)]
	dict, _, ok := bytes.Cut(prefix, []byte("stream"))
	return ok && bytes.Contains(dict, []byte(" obj")) && bytes.Contains(dict, []byte("/Type")) && bytes.Contains(dict, []byte("/XRef"))
}
