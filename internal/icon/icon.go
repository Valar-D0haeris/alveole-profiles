// Package icon draws the icons: a honeycomb cell in the colour of the profile, with its
// initials, or a picture chosen by the user. No logo of Claude or Anthropic is used.
package icon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif"  // accepted pictures
	_ "image/jpeg" // accepted pictures
	"image/png"
	"math"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var (
	sizes    = []int{16, 20, 24, 32, 48, 64, 128, 256}
	bold, _  = opentype.Parse(gobold.TTF)
	errColor = errors.New("bad color")
	// ErrPicture means the file is not a usable picture.
	ErrPicture = errors.New("bad picture")
)

// Color reads "#RRGGBB".
func Color(s string) (color.RGBA, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, errColor
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, nil
}

// Initials keeps two letters at most.
func Initials(name string) string {
	var out []rune
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if out = append(out, unicode.ToUpper([]rune(word)[0])); len(out) == 2 {
			break
		}
	}
	return string(out)
}

func ink(c color.RGBA) color.Color {
	if 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B) > 160 {
		return color.RGBA{30, 30, 30, 255}
	}
	return color.White
}

func hexagon(img *image.RGBA, cx, cy, radius float64, c color.Color) {
	b := img.Bounds()
	r := vector.NewRasterizer(b.Dx(), b.Dy())
	for i := range 6 {
		a := math.Pi/6 + float64(i)*math.Pi/3
		x, y := float32(cx+radius*math.Cos(a)), float32(cy+radius*math.Sin(a))
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	r.Draw(img, b, image.NewUniform(c), image.Point{})
}

func cell(size int, name string, c color.RGBA) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	hexagon(img, s/2, s/2, s/2, c)
	text := Initials(name)
	if size < 24 && text != "" {
		text = string([]rune(text)[:1])
	}
	face, err := opentype.NewFace(bold, &opentype.FaceOptions{Size: s * 0.42, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	d := font.Drawer{Dst: img, Src: image.NewUniform(ink(c)), Face: face}
	d.Dot = fixed.Point26_6{X: (fixed.I(size) - d.MeasureString(text)) / 2, Y: fixed.I(size/2) + face.Metrics().CapHeight/2}
	d.DrawString(text)
	return img, nil
}

// App draws the icon of the application: three cells.
func App() ([]byte, error) {
	return ico(func(size int) (image.Image, error) {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		s := float64(size)
		r := s * 0.27
		hexagon(img, s*0.26, s*0.30, r, color.RGBA{0x4F, 0x6B, 0xED, 255})
		hexagon(img, s*0.74, s*0.30, r, color.RGBA{0x2F, 0xA3, 0x7A, 255})
		hexagon(img, s*0.50, s*0.715, r, color.RGBA{0xE0, 0x9F, 0x1F, 255})
		return img, nil
	})
}

// Profile draws the icon of a profile.
func Profile(name, hex string) ([]byte, error) {
	c, err := Color(hex)
	if err != nil {
		return nil, err
	}
	return ico(func(size int) (image.Image, error) { return cell(size, name, c) })
}

// Picture turns a PNG, JPEG or GIF file into an icon.
func Picture(data []byte) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > 8000 || config.Height > 8000 {
		return nil, ErrPicture
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrPicture
	}
	b := src.Bounds()
	side := max(b.Dx(), b.Dy())
	return ico(func(size int) (image.Image, error) {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		w, h := max(1, b.Dx()*size/side), max(1, b.Dy()*size/side)
		x, y := (size-w)/2, (size-h)/2
		draw.CatmullRom.Scale(img, image.Rect(x, y, x+w, y+h), src, b, draw.Over, nil)
		return img, nil
	})
}

// Largest returns the biggest picture of an icon made here, as PNG.
func Largest(ico []byte) []byte {
	last := 6 + 16*(len(sizes)-1)
	if len(ico) < last+16 || int(binary.LittleEndian.Uint16(ico[4:])) != len(sizes) {
		return nil
	}
	start := int(binary.LittleEndian.Uint32(ico[last+12:]))
	if start > len(ico) {
		return nil
	}
	return ico[start:]
}

func ico(at func(size int) (image.Image, error)) ([]byte, error) {
	var head, body bytes.Buffer
	_ = binary.Write(&head, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	for _, size := range sizes {
		img, err := at(size)
		if err != nil {
			return nil, err
		}
		start := body.Len()
		if err := png.Encode(&body, img); err != nil {
			return nil, err
		}
		head.Write([]byte{byte(size), byte(size), 0, 0}) // 256 is written 0
		_ = binary.Write(&head, binary.LittleEndian, []uint16{1, 32})
		_ = binary.Write(&head, binary.LittleEndian, []uint32{uint32(body.Len() - start), uint32(6 + 16*len(sizes) + start)})
	}
	return append(head.Bytes(), body.Bytes()...), nil
}
