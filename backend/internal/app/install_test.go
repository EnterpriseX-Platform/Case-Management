package app_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The site can stand on a phone's home screen with the organisation's look.
func TestHomeScreen(t *testing.T) {
	k := newKit(t, nil)
	at := func(size, x, y int, colour string) color.RGBA {
		t.Helper()
		b, err := k.s.Icon(k.ctx, size, colour)
		k.ok(err)
		img, err := png.Decode(bytes.NewReader(b))
		k.ok(err)
		if img.Bounds().Dx() != size {
			t.Fatalf("%v", img.Bounds())
		}
		return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	}
	if c := at(192, 3, 3, "#aa0000"); c != (color.RGBA{0xaa, 0, 0, 255}) {
		t.Fatalf("ground %v", c)
	}
	if c := at(192, 84, 96, "#aa0000"); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("sign %v", c)
	}
	if c := at(192, 3, 3, "red;}"); c != (color.RGBA{0x0f, 0x62, 0xfe, 255}) {
		t.Fatalf("not a colour %v", c)
	}
	logo := func(w, h int) {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = []uint8{0, 128, 0, 255}[i%4]
		}
		var b bytes.Buffer
		k.ok(png.Encode(&b, img))
		_, err := k.s.SaveTheme(k.ctx, sysAdmin, &store.Theme{Product: "งานพัสดุ", Accent: "#aa0000", Logo: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())})
		k.ok(err)
	}
	logo(64, 64)
	if c := at(192, 96, 96, ""); c != (color.RGBA{0, 128, 0, 255}) {
		t.Fatalf("logo %v", c)
	}
	if c := at(192, 3, 3, ""); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("round the logo %v", c)
	}
	odd, err := k.s.Icon(k.ctx, 181, "#123456") // sizes nobody uses are not drawn, and a logo has one look
	k.ok(err)
	if usual, _ := k.s.Icon(k.ctx, 192, ""); !bytes.Equal(odd, usual) {
		t.Fatal("drawn for whatever anybody asks")
	}
	logo(320, 64) // too wide for a square
	if c := at(192, 3, 3, "#aa0000"); c != (color.RGBA{0xaa, 0, 0, 255}) {
		t.Fatalf("a wide logo %v", c)
	}
	m := k.s.Manifest(k.ctx)
	if m.Name != "งานพัสดุ" || m.StartURL != k.s.TenantPath(k.ctx)+"/home" || len(m.Icons) != 2 {
		t.Fatalf("%+v", m)
	}
	if _, err := k.s.AppManifest(k.ctx, app.Actor{ID: "x"}, "nope"); err == nil {
		t.Fatal("an app that is not there")
	}
}
