package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // logos
	"image/png"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The organisation's site, or one app of it, can stand on a phone's home
// screen like an app of its own. Nothing is kept on the phone: without a
// connection it does not open.

// WebManifest is what a browser reads before it offers to install the page.
type WebManifest struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	ShortName  string         `json:"short_name"`
	Lang       string         `json:"lang"`
	StartURL   string         `json:"start_url"`
	Scope      string         `json:"scope"`
	Display    string         `json:"display"`
	Theme      string         `json:"theme_color"`
	Background string         `json:"background_color"`
	Icons      []ManifestIcon `json:"icons"`
}

type ManifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

const defaultAccent, defaultHeader = "#0f62fe", "#161616"

// manifest names the page that opens by start. The id keeps the names of
// things: a phone takes a page with another id for another app.
func (s *Service) manifest(ctx context.Context, start, name string, t *store.Theme) *WebManifest {
	base := s.TenantPath(ctx)
	accent := firstNonEmpty(t.Accent, defaultAccent)
	m := &WebManifest{ID: base + start, Name: name, ShortName: cut(name, 24), Lang: "th", StartURL: base + s.Outward(ctx, start), Scope: base + "/", Display: "standalone",
		Theme: firstNonEmpty(t.Header, defaultHeader), Background: "#ffffff"}
	for _, n := range []int{192, 512} {
		x := strconv.Itoa(n)
		m.Icons = append(m.Icons, ManifestIcon{Src: base + "/api/public/icon?size=" + x + "&colour=" + url.QueryEscape(accent), Sizes: x + "x" + x, Type: "image/png", Purpose: "any maskable"})
	}
	return m
}

// Manifest is for the site of the organisation; it says no more than the sign-in page.
func (s *Service) Manifest(ctx context.Context) *WebManifest {
	t := s.ThemeNow(ctx).Theme // not the look of some days: an icon stays for years
	return s.manifest(ctx, "/home", firstNonEmpty(t.Product, "Case Management"), &t)
}

// AppManifest is for one app, for people who may open it.
func (s *Service) AppManifest(ctx context.Context, by Actor, key string) (*WebManifest, error) {
	la := s.liveApps(ctx)[key]
	if la == nil || la.app.Status != "live" || !s.member(by, la) {
		return nil, store.ErrNotFound
	}
	t := s.ThemeNow(ctx).Theme
	if x := la.content.Theme; x != nil {
		t.Accent, t.Header = firstNonEmpty(x.Accent, t.Accent), firstNonEmpty(x.Header, t.Header)
	}
	return s.manifest(ctx, "/a/"+key+"/home", la.content.Name.String(), &t), nil
}

// Icon draws the picture for the home screen: the logo when it fits into a
// square, else the sign of the product in the given colour.
func (s *Service) Icon(ctx context.Context, size int, colour string) ([]byte, error) {
	i, _ := slices.BinarySearch(iconSizes, size)
	size = iconSizes[min(i, len(iconSizes)-1)]
	if !hexColor.MatchString(colour) {
		colour = defaultAccent
	}
	logo := s.ThemeNow(ctx).Logo
	key := iconKey{sha256.Sum256([]byte(logo)), size, strings.ToLower(colour)}
	// one at a time, and kept: drawing takes long and anybody may ask
	s.icons.mu.Lock()
	defer s.icons.mu.Unlock()
	if b := s.icons.by[key]; b != nil {
		return b, nil
	}
	plain := key
	plain.colour = "" // a logo looks the same with every colour
	if b := s.icons.by[plain]; b != nil {
		return b, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	if drawLogo(out, logo) {
		key = plain
	} else {
		drawSign(out, colour)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		return nil, err
	}
	if s.icons.by == nil || len(s.icons.by) >= 200 {
		s.icons.by = map[iconKey][]byte{}
	}
	s.icons.by[key] = b.Bytes()
	return b.Bytes(), nil
}

var iconSizes = []int{180, 192, 512}

type iconKey struct {
	logo   [32]byte
	size   int
	colour string
}

type iconStore struct {
	mu sync.Mutex
	by map[iconKey][]byte
}

func drawLogo(out *image.RGBA, logo string) bool {
	_, data, ok := mailLogo(logo)
	if !ok {
		return false
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 32 || c.Height < 32 || c.Width > 2048 || c.Height > 2048 || c.Width*2 > c.Height*3 || c.Height*2 > c.Width*3 {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	size := out.Bounds().Dx()
	room := float64(size) * 0.7 // phones cut the corners off
	scale := room / float64(max(c.Width, c.Height))
	w, h := int(float64(c.Width)*scale), int(float64(c.Height)*scale)
	x0, y0, src := (size-w)/2, (size-h)/2, img.Bounds()
	for y := range h {
		for x := range w { // the mean of what falls on each point
			ax, bx := x*c.Width/w, max((x+1)*c.Width/w, x*c.Width/w+1)
			ay, by := y*c.Height/h, max((y+1)*c.Height/h, y*c.Height/h+1)
			var r, g, b, a, n uint64
			for j := ay; j < by; j++ {
				for i := ax; i < bx; i++ {
					cr, cg, cb, ca := img.At(src.Min.X+i, src.Min.Y+j).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}
			white := 0xffff - a/n // the colours are already multiplied by how solid they are
			out.SetRGBA(x0+x, y0+y, color.RGBA{uint8((r/n + white) >> 8), uint8((g/n + white) >> 8), uint8((b/n + white) >> 8), 255})
		}
	}
	return true
}

// drawSign is icon.svg of the web application: two arrows on a colour.
func drawSign(out *image.RGBA, colour string) {
	bg := rgb(colour)
	fg := color.RGBA{255, 255, 255, 255}
	if onColor(colour) == "#000000" {
		fg = color.RGBA{0, 0, 0, 255}
	}
	size := float64(out.Bounds().Dx())
	// where an arrow of width w that starts at x0 covers the point
	in := func(x, y, x0, w float64) bool {
		d := (y - 10) / 6 * 4
		if y > 16 {
			d = (22 - y) / 6 * 4
		}
		return y >= 10 && y <= 22 && x >= x0+d && x <= x0+w+d
	}
	const n = 4
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			on := 0.0
			for j := range n {
				for i := range n {
					px, py := (float64(x)+(float64(i)+.5)/n)*32/size, (float64(y)+(float64(j)+.5)/n)*32/size
					if in(px, py, 6, 7) {
						on++
					} else if in(px, py, 16, 6) {
						on += .55
					}
				}
			}
			on /= n * n
			mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-on) + float64(b)*on) }
			out.SetRGBA(x, y, color.RGBA{mix(bg.R, fg.R), mix(bg.G, fg.G), mix(bg.B, fg.B), 255})
		}
	}
}

func rgb(hex string) color.RGBA {
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
}
