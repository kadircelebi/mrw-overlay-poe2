package collector

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The week ends at the price the exchange gives now, and a past day is all the
// trades within twelve hours of it at that day's rate.
func TestCXWeek(t *testing.T) {
	dir := t.TempDir()
	if err := writeGzip(filepath.Join(dir, "base_items.json.gz"), []byte(`{"`+tasalio+`":{"name":"Tasalio's Rhythm"},"`+mirror+`":{"name":"Mirror of Kalandra"},"`+
		thin+`":{"name":"Thin"},"`+cxDivine+`":{"name":"Divine Orb"},"`+cxExalted+`":{"name":"Exalted Orb"}}`)); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	market := func(a, b string, qa, qb float64) string {
		return fmt.Sprintf(`{"league":"L","market_pair":["%s","%s"],"volume_traded":{"%s":%v,"%s":%v}}`, a, b, a, qa, b, qb)
	}
	for back := 1; back <= cxWeekHours+5; back++ {
		if back == 30 {
			continue // an hour that cannot be read: the day's others price it
		}
		// The Divine Orb doubles in Exalted Orbs half a day ago.
		divine := 200.0
		if back <= 12 {
			divine = 400
		}
		ms := []string{market(cxDivine, cxExalted, 10, 10*divine)}
		switch {
		case back == 1:
			ms = append(ms, market(tasalio, cxExalted, 20, 80)) // 4 ex now
		case back <= 12:
			ms = append(ms, market(tasalio, cxExalted, 20, 4000)) // neither now nor within a day's window
		case back >= 24*3-11 && back <= 24*3+12:
			ms = append(ms, market(tasalio, cxExalted, 0.1, 1)) // 2.4 units: too thin
		case back == 24*7: // half the week's first day is dear, half cheap
			ms = append(ms, market(tasalio, cxExalted, 10, 10))
		case back == 24*7+12:
			ms = append(ms, market(tasalio, cxExalted, 10, 30))
		case back > 24*7-12:
		default:
			ms = append(ms, market(tasalio, cxExalted, 20, 40)) // 2 ex
		}
		if back <= 6 {
			ms = append(ms, market(mirror, cxDivine, 2, 100)) // only since today
		}
		if back > 24 {
			ms = append(ms, market(thin, cxExalted, 20, 20)) // nothing today
		}
		at := now.Add(-time.Duration(back) * time.Hour).Unix()
		if err := writeGzip(filepath.Join(dir, "hours", strconv.FormatInt(at, 10)+".json.gz"), []byte(fmt.Sprintf(`{"next_change_id":%d,"markets":[%s]}`, at+3600, strings.Join(ms, ",")))); err != nil {
			t.Fatal(err)
		}
	}
	server := NewCXSource(dir)
	server.HTTP = &http.Client{Transport: offline{}}
	server.Week = true
	for range 2 { // the second run reads the hours the first one kept
		res, err := server.Prices(context.Background(), "L")
		if err != nil {
			t.Fatal(err)
		}
		// Seven days ago: 40 ex for 20 units, 2 ex at 200 ex a Divine Orb.
		wantWeek(t, "tasalio", res.Trends["tasalio's rhythm"], 0.01, 0.01, 0.01, 0.01, math.NaN(), 0.01, 0.01, 4.0/400)
		wantWeek(t, "exalted", res.Trends["exalted orb"], 0.005, 0.005, 0.005, 0.005, 0.005, 0.005, 0.005, 0.0025)
		for _, name := range []string{"mirror of kalandra", "thin"} {
			if w, ok := res.Trends[name]; ok {
				t.Errorf("%s has no line to draw: %v", name, w)
			}
		}
	}
	server.Week = false
	if res, err := server.Prices(context.Background(), "L"); err != nil || res.Trends != nil {
		t.Errorf("the week is read only when asked for: %v %v", err, res.Trends)
	}
}

// wantWeek compares a week, NaN standing for a day without a price.
func wantWeek(t *testing.T, name string, got []*float64, want ...float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d points, want %d", name, len(got), len(want))
	}
	for i, w := range want {
		switch {
		case math.IsNaN(w) && got[i] != nil:
			t.Errorf("%s point %d = %v, want none", name, i, *got[i])
		case !math.IsNaN(w) && (got[i] == nil || math.Abs(*got[i]/w-1) > 1e-3):
			t.Errorf("%s point %d = %v, want %v", name, i, got[i], w)
		}
	}
}
