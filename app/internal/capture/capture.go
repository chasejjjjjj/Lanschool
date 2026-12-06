package capture

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"time"

	"github.com/kbinani/screenshot"
	xdraw "golang.org/x/image/draw"
)

// Grabber captures the screen and encodes it as JPEG.
type Grabber struct {
	Scale   float64
	Quality int
	Fake    bool // synthetic test pattern instead of a real screen
	num     uint64
}

func (g *Grabber) grabImage() (image.Image, error) {
	if g.Fake {
		g.num++
		return g.fakePattern(), nil
	}
	n := screenshot.NumActiveDisplays()
	if n < 1 {
		return nil, fmt.Errorf("no active display")
	}
	return screenshot.CaptureDisplay(0)
}

func (g *Grabber) fakePattern() image.Image {
	const w, h = 1280, 720
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{30, 90, 160, 255}}, image.Point{}, draw.Src)
	t := float64(g.num) / 20
	cx := w/2 + int(400*math.Cos(t))
	cy := h/2 + int(250*math.Sin(t))
	draw.Draw(img, image.Rect(cx-60, cy-60, cx+60, cy+60), &image.Uniform{color.RGBA{230, 190, 40, 255}}, image.Point{}, draw.Src)
	return img
}

// GrabJPEG returns one JPEG frame of the screen.
func (g *Grabber) GrabJPEG() ([]byte, error) {
	img, err := g.grabImage()
	if err != nil {
		return nil, err
	}
	if g.Scale > 0 && g.Scale < 1 {
		dst := image.NewRGBA(image.Rect(0, 0,
			int(float64(img.Bounds().Dx())*g.Scale), int(float64(img.Bounds().Dy())*g.Scale)))
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
		img = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: g.Quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FrameInterval returns the delay between frames for a given fps.
func FrameInterval(fps float64) time.Duration {
	if fps < 0.5 {
		fps = 0.5
	}
	return time.Duration(float64(time.Second) / fps)
}
