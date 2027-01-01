package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"poe2filter/internal/engine"
	"poe2filter/internal/filtersim"
	"poe2filter/internal/prices"
)

// A small base filter and price list, everything on disk and fresh, so
// nothing is asked of the network.
func simService(t *testing.T) (*AppService, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, v any) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		raw, ok := v.(string)
		if !ok {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			raw = string(b)
		}
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	base := write("base.filter", `# [[0100]] Gold
Show
	BaseType == "Gold"
	StackSize >= 2000
Hide
	BaseType == "Gold"
Show
	BaseType == "Divine Orb" "Vaal Orb" "Orb of Annulment"
`)
	write("config.json", map[string]any{"config_version": 5, "custom_base_filter": base, "min_value": 50, "min_value_unit": "exalted",
		"filter_mode": "hide", "league_name": "Standard", "language": "en"})
	write("data/trade_items.json", `{"result":[{"id":"accessory","entries":[{"type":"Heavy Belt","name":"Headhunter","flags":{"unique":true}}]}]}`)
	write("data/trade_static.json", `{"result":[]}`)
	if err := prices.Save(filepath.Join(dir, "data", "prices.json"), &prices.Snapshot{SchemaVersion: prices.SchemaVersion, League: "Standard",
		Rates: prices.Rates{DivineEx: 300, ChaosEx: 20}, Currency: []prices.CurrencyPrice{
			{Name: "Divine Orb", Category: "currency", ValueEx: 300}, {Name: "Orb of Annulment", Category: "currency", ValueEx: 100}, {Name: "Vaal Orb", Category: "currency", ValueEx: 4}}}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.filter")
	return &AppService{eng: engine.New(engine.Options{Dir: dir, OutPath: out})}, out
}

func TestSimulateFilterTriesAThreshold(t *testing.T) {
	s, _ := simService(t)
	ask := func(threshold float64) map[string]string {
		got, err := s.SimulateFilter(SimRequest{Threshold: threshold, Names: []string{"Orb of Annulment", "Vaal Orb", "Gold"}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Off != (threshold == 0) {
			t.Errorf("threshold %v: off = %v", threshold, got.Off)
		}
		out := map[string]string{}
		for _, e := range got.Items {
			out[e.Name] = e.Rows[0].V
		}
		return out
	}
	for _, c := range []struct {
		threshold   float64
		annul, vaal string
	}{{-1, "show", "hide"}, {2, "show", "show"}, {200, "hide", "hide"}, {0, "show", "show"}, {-1, "show", "hide"}} {
		got := ask(c.threshold)
		if got["Orb of Annulment"] != c.annul || got["Vaal Orb"] != c.vaal || got["Gold"] != "part" {
			t.Errorf("threshold %v = %v, want %s and %s", c.threshold, got, c.annul, c.vaal)
		}
	}
	if cfg := s.eng.Config(); cfg.MinValue != 50 || cfg.ThresholdOff {
		t.Errorf("trying a threshold changed the settings: %v %v", cfg.MinValue, cfg.ThresholdOff)
	}
	got, err := s.SimulateFilter(SimRequest{Threshold: -1, Cat: "uniques", Drops: []filtersim.Drop{{Base: "Gold", Rarity: "Normal", Set: map[string]int{"StackSize": 2500}}}})
	if err != nil || len(got.Items) != 1 || got.Items[0].Name != "Headhunter" || len(got.Drops) != 1 || !got.Drops[0].Show {
		t.Errorf("uniques and one drop = %+v %v", got, err)
	}
	if _, err := s.SimulateFilter(SimRequest{Profile: "no such profile", Threshold: -1}); err == nil {
		t.Error("an unknown profile has a filter")
	}
}

func TestSimulateWrittenSpotsAnotherFilter(t *testing.T) {
	s, out := simService(t)
	if got, err := s.SimulateWritten(79); err != nil || got.Exists {
		t.Errorf("without a file = %+v %v", got, err)
	}
	made, err := s.eng.Compose(t.Context(), s.eng.Config())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte(made.Text), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SimulateWritten(79); err != nil || !got.Exists || got.Differ != 0 {
		t.Errorf("the same filter = %+v %v", got, err)
	}
	if err := os.WriteFile(out, []byte("Hide\n\tBaseType == \"Divine Orb\"\n"+made.Text), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SimulateWritten(79); err != nil || got.Differ != 1 || got.Names[0] != "Divine Orb" {
		t.Errorf("another filter = %+v %v", got, err)
	}
	s.forgetSims()
	if got, err := s.SimulateWritten(79); err != nil || got.Differ != 1 {
		t.Errorf("after the window was closed = %+v %v", got, err)
	}
}
