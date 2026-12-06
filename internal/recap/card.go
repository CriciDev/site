package recap

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const cardWidth, cardHeight = 1200, 630

var originalLogo = sync.OnceValue(func() image.Image {
	f, err := os.Open("assets/img/logo-header.png")
	if err != nil {
		return nil
	}
	defer f.Close()
	logo, _ := png.Decode(f)
	return logo
})

var cardFonts = sync.OnceValues(func() ([2]*opentype.Font, error) {
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return [2]*opentype.Font{}, err
	}
	regular, err := opentype.Parse(goregular.TTF)
	return [2]*opentype.Font{bold, regular}, err
})

func drawCard(spec card) (*image.RGBA, error) {
	fonts, err := cardFonts()
	if err != nil {
		return nil, err
	}
	title, err := opentype.NewFace(fonts[0], &opentype.FaceOptions{Size: 70, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer title.Close()
	body, err := opentype.NewFace(fonts[1], &opentype.FaceOptions{Size: 29, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer body.Close()
	small, err := opentype.NewFace(fonts[0], &opentype.FaceOptions{Size: 22, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer small.Close()

	white := color.RGBA{248, 250, 252, 255}
	muted := color.RGBA{177, 196, 213, 255}
	yellow := color.RGBA{246, 195, 67, 255}
	cyan := color.RGBA{0, 173, 216, 255}
	border := color.RGBA{41, 63, 84, 255}
	imageRGBA := image.NewRGBA(image.Rect(0, 0, cardWidth, cardHeight))
	fill := func(rect image.Rectangle, shade color.Color) {
		draw.Draw(imageRGBA, rect, image.NewUniform(shade), image.Point{}, draw.Src)
	}
	text := func(face font.Face, x, y int, value string, shade color.Color) {
		drawer := font.Drawer{Dst: imageRGBA, Src: image.NewUniform(shade), Face: face, Dot: fixed.P(x, y)}
		drawer.DrawString(value)
	}

	fill(imageRGBA.Bounds(), color.RGBA{7, 17, 31, 255})
	fill(image.Rect(0, 0, 260, 7), yellow)
	fill(image.Rect(64, 151, 1136, 153), border)
	fill(image.Rect(64, 541, 1136, 543), border)
	fill(image.Rect(64, 586, 87, 589), cyan)
	brandX := 64
	if logo := originalLogo(); logo != nil {
		xdraw.ApproxBiLinear.Scale(imageRGBA, image.Rect(64, 39, 148, 123), logo, logo.Bounds(), draw.Over, nil)
		brandX = 162
	}
	text(small, brandX, 90, "Criciúma Devs", white)
	text(small, 64, 218, spec.label, yellow)
	text(small, 101, 594, "Criciúma · Sul de Santa Catarina", muted)

	width := 1030
	if spec.photo != nil {
		width = 552
		photoRect := image.Rect(670, 184, 1136, 499)
		xdraw.ApproxBiLinear.Scale(imageRGBA, photoRect, spec.photo, centerCrop(spec.photo.Bounds(), photoRect.Size()), draw.Over, nil)
		if spec.credit != "" {
			label := fitLine(small, "Crédito · "+spec.credit, photoRect.Dx())
			text(small, photoRect.Min.X, 529, label, muted)
		}
	}

	y := 303
	for _, line := range wrapTitle(title, spec.title, width, 3) {
		text(title, 64, y, line, white)
		y += 70
	}
	if spec.description != "" {
		text(body, 64, min(y+9, 507), fitLine(body, spec.description, width), muted)
	}
	if spec.photo == nil && spec.credit != "" {
		text(small, 64, 530, fitLine(small, "Crédito · "+spec.credit, width), muted)
	}
	return imageRGBA, nil
}

func centerCrop(bounds image.Rectangle, target image.Point) image.Rectangle {
	w, h := bounds.Dx(), bounds.Dy()
	if w*target.Y > h*target.X {
		w = max(1, h*target.X/target.Y)
	} else {
		h = max(1, w*target.Y/target.X)
	}
	minX := bounds.Min.X + (bounds.Dx()-w)/2
	minY := bounds.Min.Y + (bounds.Dy()-h)/2
	return image.Rect(minX, minY, minX+w, minY+h)
}

func wrapTitle(face font.Face, text string, width, maxLines int) []string {
	words := strings.Fields(text)
	var lines []string
	for len(words) > 0 && len(lines) < maxLines {
		line := words[0]
		words = words[1:]
		for len(words) > 0 {
			next := line + " " + words[0]
			if font.MeasureString(face, next).Ceil() > width {
				break
			}
			line = next
			words = words[1:]
		}
		if len(lines) == maxLines-1 && len(words) > 0 {
			line += "…"
		}
		lines = append(lines, fitLine(face, line, width))
	}
	return lines
}

func fitLine(face font.Face, text string, width int) string {
	text = strings.Join(strings.Fields(text), " ")
	if font.MeasureString(face, text).Ceil() <= width {
		return text
	}
	room := fixed.I(width) - font.MeasureString(face, "…")
	var end int
	for i, r := range text {
		end = i
		room -= font.MeasureString(face, string(r))
		if room < 0 {
			break
		}
	}
	return strings.TrimRight(text[:end], " …") + "…"
}
