//go:build linux && cgo

package overlay

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestTesseractLang(t *testing.T) {
	tests := []struct {
		tag  string
		want string
	}{
		{"en-US", "eng"},
		{"tr-TR", "tur"},
		{"ru-RU", "rus"},
		{"zh-Hant", "chi_tra"},
		{"zh-TW", "chi_tra"},
		{"zh-CN", "chi_sim"},
		{"de-DE", "deu"},
		{"fr-FR", "fra"},
		{"es-ES", "spa"},
		{"pt-BR", "por"},
		{"ja-JP", "jpn"},
		{"ko-KR", "kor"},
		{"th-TH", "tha"},
		{"", "eng"},
	}
	for _, tc := range tests {
		if got := tesseractLang(tc.tag); got != tc.want {
			t.Fatalf("tesseractLang(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}
}

func TestParseTesseractTSV(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t1920\t1080\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t100\t200\t50\t20\t95\tDivine\n" +
		"5\t1\t1\t1\t1\t2\t155\t198\t35\t22\t96\tOrb\n" +
		"5\t1\t1\t1\t1\t3\t195\t205\t4\t10\t70\t.\n" +
		"5\t1\t2\t1\t1\t1\t300\t400\t60\t18\t92\tConfirm\n"

	got := parseTesseractTSV([]byte(tsv))
	if len(got) != 2 {
		t.Fatalf("len(parseTesseractTSV) = %d, want 2", len(got))
	}
	if got[0].Text != "Divine Orb ." {
		t.Fatalf("line 0 text = %q, want %q", got[0].Text, "Divine Orb .")
	}
	if got[0].X != 100 || got[0].Y != 198 || got[0].W != 99 || got[0].H != 22 {
		t.Fatalf("line 0 box = (%v,%v,%v,%v), want (100,198,99,22)", got[0].X, got[0].Y, got[0].W, got[0].H)
	}
	// Trailing "." is not a real word, so TextRight should stop at "Orb" (155+35 = 190).
	if got[0].TextRight != 190 {
		t.Fatalf("line 0 TextRight = %v, want 190", got[0].TextRight)
	}
	if got[1].Text != "Confirm" || got[1].TextRight != 360 {
		t.Fatalf("line 1 = %+v, want Confirm with TextRight=360", got[1])
	}
}

func TestCropToRGBA(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 80))
	src.SetRGBA(25, 30, color.RGBA{R: 12, G: 34, B: 56, A: 255})

	cropped := cropToRGBA(src, image.Rect(20, 25, 120, 60))
	if cropped.Bounds() != image.Rect(0, 0, 80, 35) {
		t.Fatalf("cropped bounds = %v, want (0,0)-(80,35)", cropped.Bounds())
	}
	got := cropped.RGBAAt(5, 5)
	want := color.RGBA{R: 12, G: 34, B: 56, A: 255}
	if got != want {
		t.Fatalf("cropped pixel = %+v, want %+v", got, want)
	}
}

func TestEncodePPMAndUpscaleBilinear(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	src.SetRGBA(1, 0, color.RGBA{R: 110, G: 120, B: 130, A: 255})
	src.SetRGBA(0, 1, color.RGBA{R: 20, G: 40, B: 60, A: 255})
	src.SetRGBA(1, 1, color.RGBA{R: 220, G: 240, B: 250, A: 255})

	ppm := encodePPM(src)
	wantHeader := []byte("P6\n2 2\n255\n")
	if !bytes.HasPrefix(ppm, wantHeader) {
		t.Fatalf("PPM header mismatch: got %q", ppm[:min(len(ppm), 16)])
	}
	if len(ppm) != len(wantHeader)+2*2*3 {
		t.Fatalf("PPM length = %d, want %d", len(ppm), len(wantHeader)+12)
	}

	up := upscaleBilinear(src, 2)
	if up.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("upscaled bounds = %v, want (0,0)-(4,4)", up.Bounds())
	}
	if p := up.RGBAAt(0, 0); p != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("corner pixel = %+v, want {10 20 30 255}", p)
	}
	if p := up.RGBAAt(3, 3); p != (color.RGBA{R: 220, G: 240, B: 250, A: 255}) {
		t.Fatalf("bottom-right pixel = %+v, want {220 240 250 255}", p)
	}
}
