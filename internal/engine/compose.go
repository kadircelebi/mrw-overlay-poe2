package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/i18n"
	"poe2filter/internal/neversink"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

// ruleSources is what a filter is made from besides the settings.
type ruleSources struct {
	base  string // the base filter, in the game's current names
	names *filter.GameNames
	ns    map[string]filter.Theme // the base filter's own looks
	snap  *prices.Snapshot
	valid map[string]string // names a rule may use, by their lower case
	// tradeBases are the equipment bases of the trade site's item list,
	// lowLevel those too low to be priced as exceptional.
	tradeBases, lowLevel []string
	ex                   trade.Exceptions
}

// gather reads the names a rule may use and drops the prices of bases that
// are no longer scanned. snap may be nil; log hears what could not be read.
func (r *ruleSources) gather(ctx context.Context, dataDir string, snap *prices.Snapshot, log func(key string, err error)) {
	r.snap = snap
	r.valid = neversink.BaseTypes(r.base)
	add := func(list []string) {
		for _, n := range list {
			if _, ok := r.valid[strings.ToLower(n)]; !ok {
				r.valid[strings.ToLower(n)] = n
			}
		}
	}
	// The base filter is one source of valid base names, the trade item list is
	// the other and it is complete: a base NeverSink never mentions used to be
	// unknown to us, which meant it could not be priced and could not be named
	// in a rule, so it fell through to the catch-all and was always shown.
	tradeBases, err := trade.EquipmentBaseTypes(ctx, filepath.Join(dataDir, "trade_items.json"))
	if err != nil {
		log("log.basesFailed", err)
	}
	r.tradeBases = tradeBases
	add(tradeBases)
	// The exchange's list is the third: what it trades and the base filter
	// matches by class only (a pinnacle key) or does not know yet (an omen of
	// the newest patch) had a price here and no rule to carry it.
	exchange, err := trade.ExchangeNames(ctx, filepath.Join(dataDir, "trade_static.json"))
	if err != nil {
		log("log.exchangeFailed", err)
	}
	add(exchange)
	r.names.DropGone(r.valid) // the trade lists can lag behind the game

	r.ex.Valuable, r.ex.Chance = neversink.ExceptionalBaseLists(r.base)
	if len(tradeBases) == 0 || snap == nil {
		return
	}
	r.lowLevel = trade.LowLevelBases(tradeBases, r.ex)
	// A price for a base no longer scanned (from a scan server not yet
	// updated, or an older local scan) would go stale unseen.
	keep := map[string]bool{}
	for _, c := range trade.BuildCandidates(tradeBases, r.ex) {
		keep[c.Base] = true
	}
	kept := make([]prices.ExceptionalPrice, 0, len(snap.Exceptional))
	for _, p := range snap.Exceptional {
		if keep[p.Base] {
			kept = append(kept, p)
		}
	}
	cp := *snap
	cp.Exceptional = kept
	r.snap = &cp
}

// compose makes the filter for cfg: the base filter with its looks applied
// and the block of our own rules that goes into it.
func (r *ruleSources) compose(cfg filter.Config) (base, block string, st filter.Stats, check filter.SelfCheckResult) {
	cfg.Stacked = filter.StackedBases(neversink.StackedBases(r.base))
	cfg.Exotics = neversink.ExoticBlocks(r.base)
	cfg.LowLevelExceptional = r.lowLevel
	block, st = filter.GenerateDynamicFilterBlock(cfg, r.snap, r.valid, r.ns)
	// A value the game does not know makes it refuse the whole filter; one a
	// patch removed is taken out here instead (see filter.SelfCheck).
	// Known classes: the base filter's own and the game's (the base filter
	// names only the classes its rules need).
	block, check = filter.SelfCheck(block, r.names.AddClasses(neversink.Classes(r.base)), r.valid,
		neversink.LooseBaseTypes(r.base))
	return filter.RestyleBase(r.base, cfg, r.ns), block, st, check
}

// Composed is a filter made without writing it anywhere.
type Composed struct {
	Config      filter.Config
	Prices      *prices.Snapshot
	ThresholdEx float64
	Text        string
}

// Compose makes the filter cfg would write with the prices at hand, and
// writes nothing. A base filter that is not on disk yet is downloaded.
func (e *Engine) Compose(ctx context.Context, cfg filter.Config) (*Composed, error) {
	cfg.Normalize()
	path, err := e.basePath(ctx, cfg)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// From disk, not e.snap: that one has lost the prices the base filter of
	// another strictness would have kept.
	snap, err := prices.Load(e.snapshotPath())
	if err != nil {
		return nil, errors.New(i18n.T("sim.noPrices"))
	}
	r := ruleSources{names: filter.BuiltInGameNames()}
	r.base, _ = r.names.AdaptBase(string(raw))
	_, r.ns = nsThemes(r.base)
	r.gather(ctx, e.dataDir, r.names.AdaptPrices(snap), func(string, error) {})
	if dest, err := e.FilterPath(); err == nil {
		cfg, _ = cfg.WithoutMissingSoundFiles(filepath.Dir(dest))
	}
	base, block, st, _ := r.compose(cfg)
	return &Composed{Config: cfg, Prices: r.snap, ThresholdEx: st.ThresholdEx, Text: filter.Inject(base, block)}, nil
}

// ProfileConfig returns a profile's settings; the active one's are the live
// ones. An empty name is the active profile.
func (e *Engine) ProfileConfig(name string) (filter.Config, error) {
	e.profileMu.Lock()
	defer e.profileMu.Unlock()
	st := e.loadProfiles()
	if name == "" || strings.EqualFold(name, st.Active) {
		return e.Config(), nil
	}
	i := st.indexOf(name)
	if i < 0 {
		return filter.Config{}, fmt.Errorf(i18n.T("err.profileMissing"), name)
	}
	return st.Profiles[i].Config, nil
}

// PricesStamp changes whenever new prices are saved.
func (e *Engine) PricesStamp() string {
	info, err := os.Stat(e.snapshotPath())
	if err != nil {
		return ""
	}
	return info.ModTime().Format(time.RFC3339Nano)
}

// Uniques lists the game's uniques with their bases.
func (e *Engine) Uniques(ctx context.Context) ([]trade.UniqueItem, error) {
	return trade.Uniques(ctx, filepath.Join(e.dataDir, "trade_items.json"))
}
