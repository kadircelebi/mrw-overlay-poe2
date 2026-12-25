//go:build linux && cgo

package overlay

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var (
	ocrLangMu sync.RWMutex
	ocrLang   = "en-US"
)

// SetOCRLanguage sets the preferred BCP-47 language tag for screen OCR.
func SetOCRLanguage(tag string) {
	ocrLangMu.Lock()
	defer ocrLangMu.Unlock()
	if strings.TrimSpace(tag) == "" {
		ocrLang = "en-US"
		return
	}
	ocrLang = tag
}

func currentOCRLanguage() string {
	ocrLangMu.RLock()
	defer ocrLangMu.RUnlock()
	return ocrLang
}

func tesseractLang(tag string) string {
	low := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case strings.HasPrefix(low, "tr"):
		return "tur"
	case strings.HasPrefix(low, "ru"):
		return "rus"
	case low == "zh-tw" || low == "zh-hk" || low == "zh-mo" || strings.Contains(low, "hant"):
		return "chi_tra"
	case strings.HasPrefix(low, "zh"):
		return "chi_sim"
	case strings.HasPrefix(low, "de"):
		return "deu"
	case strings.HasPrefix(low, "fr"):
		return "fra"
	case strings.HasPrefix(low, "es"):
		return "spa"
	case strings.HasPrefix(low, "pt"):
		return "por"
	case strings.HasPrefix(low, "ja"):
		return "jpn"
	case strings.HasPrefix(low, "ko"):
		return "kor"
	case strings.HasPrefix(low, "th"):
		return "tha"
	default:
		return "eng"
	}
}

var (
	tesseractLangsOnce  sync.Once
	tesseractLangsCache map[string]bool
)

func installedTesseractLangs() map[string]bool {
	tesseractLangsOnce.Do(func() {
		out, err := exec.Command("tesseract", "--list-langs").Output()
		if err != nil {
			return
		}
		langs := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			s := strings.TrimSpace(line)
			if s == "" || strings.HasPrefix(s, "List of available languages") {
				continue
			}
			langs[s] = true
		}
		tesseractLangsCache = langs
	})
	return tesseractLangsCache
}

// OCRLanguageInstalled reports whether Tesseract has traineddata for tag.
func OCRLanguageInstalled(tag string) bool {
	langs := installedTesseractLangs()
	if len(langs) == 0 {
		return false
	}
	return langs[tesseractLang(tag)]
}

func encodePPM(img *image.RGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	header := fmt.Sprintf("P6\n%d %d\n255\n", w, h)
	out := make([]byte, len(header)+w*h*3)
	copy(out, header)
	dst := out[len(header):]
	pos := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowOff := img.PixOffset(b.Min.X, y)
		for x := 0; x < w; x++ {
			s := rowOff + x*4
			dst[pos] = img.Pix[s]
			dst[pos+1] = img.Pix[s+1]
			dst[pos+2] = img.Pix[s+2]
			pos += 3
		}
	}
	return out
}

func encodePGMContrast(img *image.RGBA, factor float64) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	header := fmt.Sprintf("P5\n%d %d\n255\n", w, h)
	out := make([]byte, len(header)+w*h)
	copy(out, header)
	dst := out[len(header):]
	pos := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowOff := img.PixOffset(b.Min.X, y)
		for x := 0; x < w; x++ {
			s := rowOff + x*4
			l := float64((299*uint32(img.Pix[s]) + 587*uint32(img.Pix[s+1]) + 114*uint32(img.Pix[s+2]) + 500) / 1000)
			c := 128.0 + (l-128.0)*factor
			if c < 0 {
				dst[pos] = 0
			} else if c > 255 {
				dst[pos] = 255
			} else {
				dst[pos] = uint8(c + 0.5)
			}
			pos++
		}
	}
	return out
}

func upscaleBilinear(img *image.RGBA, scale int) *image.RGBA {
	if img == nil || scale <= 1 {
		return img
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return img
	}
	dw, dh := sw*scale, sh*scale
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	fScale := float64(scale)
	for dy := 0; dy < dh; dy++ {
		sy := (float64(dy)+0.5)/fScale - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := min(y0+1, sh-1)
		fy := sy - float64(y0)
		wy0 := 1 - fy
		row0 := img.PixOffset(b.Min.X, b.Min.Y+y0)
		row1 := img.PixOffset(b.Min.X, b.Min.Y+y1)
		dRow := dst.PixOffset(0, dy)
		for dx := 0; dx < dw; dx++ {
			sx := (float64(dx)+0.5)/fScale - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := min(x0+1, sw-1)
			fx := sx - float64(x0)
			wx0 := 1 - fx

			i00 := row0 + x0*4
			i10 := row0 + x1*4
			i01 := row1 + x0*4
			i11 := row1 + x1*4

			w00 := wx0 * wy0
			w10 := fx * wy0
			w01 := wx0 * fy
			w11 := fx * fy

			di := dRow + dx*4
			dst.Pix[di] = uint8(float64(img.Pix[i00])*w00 + float64(img.Pix[i10])*w10 + float64(img.Pix[i01])*w01 + float64(img.Pix[i11])*w11 + 0.5)
			dst.Pix[di+1] = uint8(float64(img.Pix[i00+1])*w00 + float64(img.Pix[i10+1])*w10 + float64(img.Pix[i01+1])*w01 + float64(img.Pix[i11+1])*w11 + 0.5)
			dst.Pix[di+2] = uint8(float64(img.Pix[i00+2])*w00 + float64(img.Pix[i10+2])*w10 + float64(img.Pix[i01+2])*w01 + float64(img.Pix[i11+2])*w11 + 0.5)
			dst.Pix[di+3] = 255
		}
	}
	return dst
}

func recognizeRGBA(img *image.RGBA) ([]OcrLine, error) {
	return recognizeRGBAScaled(img, 1)
}

func recognizeRGBAScaled(img *image.RGBA, scale int) ([]OcrLine, error) {
	return recognizeRGBAWith(img, scale, 0, "11")
}

func recognizeRGBAContrast(img *image.RGBA, scale int) ([]OcrLine, error) {
	return recognizeRGBAWith(img, scale, 2.0, "11")
}

func recognizeRGBASingleLine(img *image.RGBA, scale int) ([]OcrLine, error) {
	return recognizeRGBAWith(img, scale, 1.5, "7")
}

func recognizeRGBAWith(img *image.RGBA, scale int, contrastFactor float64, psm string) ([]OcrLine, error) {
	if img == nil || img.Bounds().Empty() {
		return nil, errors.New("empty image")
	}
	if scale < 1 {
		scale = 1
	}
	inImg := upscaleBilinear(img, scale)
	var payload []byte
	if contrastFactor > 0 {
		payload = encodePGMContrast(inImg, contrastFactor)
	} else {
		payload = encodePPM(inImg)
	}
	lang := tesseractLang(currentOCRLanguage())
	if langs := installedTesseractLangs(); len(langs) > 0 && !langs[lang] {
		if langs["eng"] {
			lang = "eng"
		}
	}
	cmd := exec.Command("tesseract", "stdin", "stdout", "--psm", psm, "-l", lang, "tsv")
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := parseTesseractTSV(out)
	if scale > 1 {
		f := float64(scale)
		for i := range lines {
			lines[i].X /= f
			lines[i].Y /= f
			lines[i].W /= f
			lines[i].H /= f
			lines[i].TextRight /= f
		}
	}
	return lines, nil
}

type tsvLineKey struct {
	block, par, line int
}

type tsvWord struct {
	text  string
	x, y  float64
	w, h  float64
	right float64
}

func parseTesseractTSV(tsv []byte) []OcrLine {
	var order []tsvLineKey
	grouped := map[tsvLineKey][]tsvWord{}

	lines := strings.Split(string(tsv), "\n")
	for i, row := range lines {
		if i == 0 || strings.TrimSpace(row) == "" {
			continue
		}
		cols := strings.Split(row, "\t")
		if len(cols) < 12 {
			continue
		}
		level, err := strconv.Atoi(strings.TrimSpace(cols[0]))
		if err != nil || level != 5 {
			continue
		}
		text := strings.TrimSpace(cols[11])
		if text == "" {
			continue
		}
		block, _ := strconv.Atoi(cols[2])
		par, _ := strconv.Atoi(cols[3])
		lineNum, _ := strconv.Atoi(cols[4])
		left, errL := strconv.ParseFloat(cols[6], 64)
		top, errT := strconv.ParseFloat(cols[7], 64)
		width, errW := strconv.ParseFloat(cols[8], 64)
		height, errH := strconv.ParseFloat(cols[9], 64)
		if errL != nil || errT != nil || errW != nil || errH != nil {
			continue
		}
		key := tsvLineKey{block: block, par: par, line: lineNum}
		if _, exists := grouped[key]; !exists {
			order = append(order, key)
		}
		grouped[key] = append(grouped[key], tsvWord{
			text:  text,
			x:     left,
			y:     top,
			w:     width,
			h:     height,
			right: left + width,
		})
	}

	out := make([]OcrLine, 0, len(order))
	for _, key := range order {
		words := grouped[key]
		if len(words) == 0 {
			continue
		}
		minX, minY := words[0].x, words[0].y
		maxX, maxY := words[0].right, words[0].y+words[0].h
		var text strings.Builder
		var textRight float64
		for i, w := range words {
			minX = min(minX, w.x)
			minY = min(minY, w.y)
			maxX = max(maxX, w.right)
			maxY = max(maxY, w.y+w.h)
			if i > 0 {
				text.WriteByte(' ')
			}
			text.WriteString(w.text)
			if isRealWord(w.text) {
				textRight = w.right
			}
		}
		out = append(out, OcrLine{
			Text:      text.String(),
			X:         minX,
			Y:         minY,
			W:         maxX - minX,
			H:         maxY - minY,
			TextRight: textRight,
		})
	}
	return mergeAdjacentOcrLines(out)
}

// mergeAdjacentOcrLines joins horizontally adjacent fragments that Tesseract
// --psm 11 split into separate blocks on the same text baseline (e.g.
// "3x Glassblower" + "auble" or "1x" + "Expansive Alloy").
func mergeAdjacentOcrLines(lines []OcrLine) []OcrLine {
	if len(lines) < 2 {
		return lines
	}
	sorted := slices.Clone(lines)
	slices.SortFunc(sorted, func(a, b OcrLine) int {
		if c := cmp.Compare(a.X, b.X); c != 0 {
			return c
		}
		return cmp.Compare(a.Y, b.Y)
	})
	var merged []OcrLine
	for _, cur := range sorted {
		bestIdx := -1
		bestGap := math.Inf(1)
		curMid := cur.Y + cur.H/2
		for i := range merged {
			prev := merged[i]
			if prev.H <= 0 || cur.H <= 0 {
				continue
			}
			prevMid := prev.Y + prev.H/2
			if math.Abs(curMid-prevMid) > 0.55*min(prev.H, cur.H) {
				continue
			}
			gap := cur.X - (prev.X + prev.W)
			maxGap := 2.5 * max(prev.H, cur.H)
			if gap < -4 || gap > maxGap {
				continue
			}
			if !isRealWord(cur.Text) {
				continue
			}
			if gap < bestGap {
				bestGap = gap
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			merged = append(merged, cur)
			continue
		}
		prev := &merged[bestIdx]
		prev.Text = prev.Text + " " + cur.Text
		minX := min(prev.X, cur.X)
		minY := min(prev.Y, cur.Y)
		maxX := max(prev.X+prev.W, cur.X+cur.W)
		maxY := max(prev.Y+prev.H, cur.Y+cur.H)
		prev.X, prev.Y, prev.W, prev.H = minX, minY, maxX-minX, maxY-minY
		if cur.TextRight > prev.TextRight {
			prev.TextRight = cur.TextRight
		}
	}
	return merged
}

// ReadGameText captures the game client area, runs Tesseract OCR, and returns
// lines along with the cursor position relative to the client area.
func ReadGameText() ([]OcrLine, int, int, error) {
	img, area, err := CaptureGameClient()
	if err != nil {
		return nil, 0, 0, err
	}
	lines, err := recognizeRGBA(img)
	if err != nil {
		return nil, 0, 0, err
	}
	cx, cy, ok := CursorPosition()
	if !ok {
		return lines, area.Dx() / 2, area.Dy() / 2, nil
	}
	return lines, cx - area.Min.X, cy - area.Min.Y, nil
}

var linuxRunePanelWidths = []float64{0.5, 0.6, 0.7}

// ReadGamePanels captures the left side of the game window and reads either
// the Well of Souls panel or the Expedition/Ritual rune panel.
func ReadGamePanels(currencyNames []string, copied func(), first func(shot *image.RGBA, height int) bool) (GamePanels, image.Rectangle, error) {
	client, ok := GameClient()
	if !ok || client.Empty() {
		return GamePanels{}, image.Rectangle{}, errors.New("game window not found")
	}
	w, h := client.Dx(), client.Dy()
	captured := int(float64(w) * linuxRunePanelWidths[len(linuxRunePanelWidths)-1])
	shotRect := image.Rect(client.Min.X, client.Min.Y, client.Min.X+captured, client.Max.Y)
	img, err := CaptureScreenRect(shotRect)
	if copied != nil {
		copied()
	}
	if err != nil {
		return GamePanels{}, client, err
	}
	if first != nil && first(img, h) {
		return GamePanels{Shot: img}, client, nil
	}
	var (
		widest  []OcrLine
		lines2x []OcrLine
	)
	if h <= 1440 {
		subW := min(captured, max(1, int(float64(w)*0.42)))
		subH := min(h, max(1, int(float64(h)*0.85)))
		sub := cropToRGBA(img, image.Rect(0, 0, subW, subH))
		var (
			wg   sync.WaitGroup
			err1 error
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			widest, err1 = recognizeRGBA(img)
		}()
		go func() {
			defer wg.Done()
			lines2x, _ = recognizeRGBAContrast(sub, 2)
		}()
		wg.Wait()
		if err1 != nil {
			return GamePanels{}, client, err1
		}
	} else {
		widest, err = recognizeRGBA(img)
		if err != nil {
			return GamePanels{}, client, err
		}
	}
	well, ok := FindWellOfSouls(widest, float64(w))
	if !ok {
		if title, found := wellTitle(widest); found {
			if button, found := wellButtonAt(widest, title, float64(w), float64(h)); found {
				widest = append(slices.Clone(widest), button)
				well, ok = FindWellOfSouls(widest, float64(w))
			}
		}
	}
	if ok {
		return GamePanels{Well: well, IsWell: true}, client, nil
	}
	rows, err := readLinuxRunePanelWith(img, captured, w, h, currencyNames, widest, lines2x)
	panels := GamePanels{Runes: rows, Lines: widest}
	if err == nil && len(panels.Runes) == 0 {
		panels.Shot = img
	}
	return panels, client, err
}

func filterLinesWithinWidth(lines []OcrLine, width float64) []OcrLine {
	var out []OcrLine
	for _, l := range lines {
		if l.X < width && l.Right() <= width+8 {
			out = append(out, l)
		}
	}
	return out
}

func readLinuxRunePanelWith(img *image.RGBA, captured, w, h int, currencyNames []string, widest, pre2x []OcrLine) ([]RuneRow, error) {
	names := nameKeys(currencyNames)
	var rows []RuneRow
	for _, share := range linuxRunePanelWidths {
		width := min(captured, int(float64(w)*share))
		var lines []OcrLine
		if widest != nil {
			if width == captured {
				lines = widest
			} else {
				lines = filterLinesWithinWidth(widest, float64(width))
			}
		} else {
			sub := cropToRGBA(img, image.Rect(0, 0, width, h))
			var err error
			if lines, err = recognizeRGBA(sub); err != nil {
				return nil, err
			}
		}
		if found, ok := FindRunePanel(lines, currencyNames); ok {
			rows = mergeRunePanels(rows, found)
		}
	}
	lines2x := pre2x
	if lines2x == nil && len(rows) == 0 {
		subW := min(captured, max(1, int(float64(w)*0.42)))
		subH := min(h, max(1, int(float64(h)*0.85)))
		sub := cropToRGBA(img, image.Rect(0, 0, subW, subH))
		lines2x, _ = recognizeRGBAContrast(sub, 2)
	}
	if len(lines2x) > 0 {
		if found, ok := FindRunePanel(lines2x, currencyNames); ok {
			rows = mergeRunePanels(rows, found)
		}
	}
	rows = fillMissingRuneRows(img, captured, h, rows, names)
	for i := range rows {
		if rows[i].CountRead && rows[i].Name != "" {
			continue
		}
		for _, b := range recountBoxes(rows[i], rows) {
			x0, y0, x1, y1 := b[0], b[1], min(b[2], captured), min(b[3], h)
			if x1-x0 < 8 || y1-y0 < 8 {
				continue
			}
			sub := cropToRGBA(img, image.Rect(x0, y0, x1, y1))
			if lines, err := recognizeRGBASingleLine(sub, 3); err == nil {
				if recountFrom(&rows[i], ownLines(lines, float64(y0), i, rows), names); rows[i].CountRead && rows[i].Name != "" {
					break
				}
			}
		}
	}
	return rows, nil
}

// fillMissingRuneRows probes empty vertical slots between, above, or below
// detected Runeshape rows using single-line OCR (--psm 7, 3x contrast 1.5).
func fillMissingRuneRows(img *image.RGBA, captured, h int, rows []RuneRow, names map[string]string) []RuneRow {
	if len(rows) == 0 {
		return rows
	}
	hs := make([]float64, 0, len(rows))
	rs := make([]float64, 0, len(rows))
	for _, r := range rows {
		if r.H > 0 {
			hs = append(hs, r.H)
		}
		if r.Right > 0 {
			rs = append(rs, r.Right)
		}
	}
	if len(hs) == 0 || len(rs) == 0 {
		return rows
	}
	slices.Sort(hs)
	slices.Sort(rs)
	rowH := hs[len(hs)/2]
	panelRight := rs[len(rs)/2]

	var probeYs []float64
	if len(rows) == 1 {
		// Standard 1-line row pitch (~4.35% of screen height) and tall 2-line
		// card pitch (~7.6%, e.g. 5-rune recipes like Medved's Saga).
		for _, frac := range []float64{0.0435, 0.076} {
			step := float64(h) * frac
			if y := rows[0].Y - step; y > float64(h)*0.12 {
				probeYs = append(probeYs, y)
			}
			if y := rows[0].Y + step; y+rowH < float64(h)*0.75 {
				probeYs = append(probeYs, y)
			}
		}
	} else {
		step := 0.0
		for i := 1; i < len(rows); i++ {
			dy := rows[i].Y - rows[i-1].Y
			if dy >= 1.8*rowH && dy <= 4.5*rowH {
				if step == 0 || dy < step {
					step = dy
				}
			}
		}
		if step == 0 {
			step = float64(h) * 0.0435
		}
		for i := 1; i < len(rows); i++ {
			gap := rows[i].Y - rows[i-1].Y
			if gap > step*1.6 && gap < step*5.5 {
				n := int(math.Round(gap / step))
				for k := 1; k < n; k++ {
					probeYs = append(probeYs, rows[i-1].Y+float64(k)*step)
				}
			}
		}
		for y := rows[0].Y - step; y > float64(h)*0.12; y -= step {
			probeYs = append(probeYs, y)
		}
		if y := rows[len(rows)-1].Y + step; y+rowH < float64(h)*0.75 {
			probeYs = append(probeYs, y)
		}
	}
	if len(probeYs) == 0 {
		return rows
	}
	if len(probeYs) > 8 {
		probeYs = probeYs[:8]
	}

	var recovered []RuneRow
	for _, py := range probeYs {
		x0 := max(0, int(panelRight-18*rowH))
		x1 := min(captured, int(panelRight+4))
		y0 := max(0, int(py-rowH*0.8))
		y1 := min(h, int(py+rowH*1.8))
		if x1-x0 < 24 || y1-y0 < 10 {
			continue
		}
		sub := cropToRGBA(img, image.Rect(x0, y0, x1, y1))
		lines, err := recognizeRGBASingleLine(sub, 3)
		if err != nil {
			continue
		}
		for _, line := range lines {
			clean := strings.TrimSpace(strings.Trim(line.Text, " |[]():;.,'\"‘’"))
			if clean == "" {
				continue
			}
			count, rest := splitCount(clean)
			name, ok := matchRowName(rest, names)
			if !ok {
				continue
			}
			recovered = append(recovered, RuneRow{
				Text:      compactCJK(clean),
				Name:      name,
				Count:     count,
				CountRead: rest != clean,
				X:         float64(x0) + line.X,
				Y:         float64(y0) + line.Y,
				W:         line.W,
				H:         line.H,
				Right:     panelRight,
			})
			break
		}
	}
	if len(recovered) == 0 {
		return rows
	}
	return mergeRunePanels(rows, recovered)
}
