// Package pob runs Path of Building (PoE2, MIT) without a window, in a child
// process of the app, to show what an item would change in the player's
// build. The engine runs only while it is used: it starts with the first
// request and stops after Options.Idle without one. The build (with changes
// made in the window and the chosen main skill) is kept in build.json and
// loaded again whenever the engine comes back.
package pob

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// States of the build comparison.
const (
	StateUnavailable = "unavailable" // Path of Building is not part of this build of the app
	StateOff         = "off"         // no build: nothing runs
	StateSleeping    = "sleeping"    // a build is kept, the engine is stopped
	StateStarting    = "starting"
	StateReady       = "ready"
)

// Status is what the window shows about the engine.
type Status struct {
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Version  string `json:"version,omitempty"` // Path of Building's
	HasBuild bool   `json:"hasBuild"`
	// IdleLeft is how many seconds the engine has left unused before it stops.
	IdleLeft int `json:"idleLeft"`
	Idle     int `json:"idle"`
	// Rev changes whenever the build does (another code, main skill or an
	// edit), so a window knows its earlier results are stale.
	Rev int64 `json:"rev"`
}

// Verify compares the values PoB saved in the code with the engine's own.
type Verify struct {
	Values int `json:"values"`
	Same   int `json:"same"`
}

// View is the build window's content.
type View struct {
	Build  Build   `json:"build"`
	Verify *Verify `json:"verify,omitempty"`
	// CodeItems is how many items the code holds; PoB may load fewer.
	CodeItems int `json:"codeItems"`
	// Edited: the build was changed in the window since the code was pasted.
	Edited bool `json:"edited"`
}

// Options set up a Manager.
type Options struct {
	ExeDir    string // a pob folder here is used before the built-in files
	CacheDir  string // where the built-in files are unpacked
	StorePath string // build.json
	Idle      time.Duration
	// Command starts the engine for the files in dir; nil runs this program
	// with -pob-engine.
	Command  func(dir string) (*exec.Cmd, error)
	Logf     func(format string, args ...any)
	OnChange func(Status)
}

// Manager owns the engine process and the player's build.
type Manager struct {
	opt Options

	mu         sync.Mutex // one request at a time; guards the fields below
	cmd        *exec.Cmd
	in         io.WriteCloser
	out        *bufio.Reader
	build      saved
	xml        string
	savedStats map[string]string
	verify     *Verify

	state   atomic.Value // string
	errMsg  atomic.Value // string
	version atomic.Value // string
	lastUse atomic.Int64
	rev     atomic.Int64
	done    chan struct{}
}

// New reads the kept build; the engine starts only when it is needed.
func New(opt Options) *Manager {
	if opt.Idle <= 0 {
		opt.Idle = 5 * time.Minute
	}
	if opt.Logf == nil {
		opt.Logf = func(string, ...any) {}
	}
	m := &Manager{opt: opt, done: make(chan struct{})}
	m.errMsg.Store("")
	m.version.Store("")
	if s, err := readSaved(opt.StorePath); err != nil {
		opt.Logf("pob: build.json: %v", err)
	} else if s.Code != "" {
		if x, err := DecodeBuild(s.Code); err == nil {
			m.build, m.xml, m.savedStats = s, x, savedStats(x)
		} else {
			opt.Logf("pob: kept build unreadable: %v", err)
		}
	}
	m.state.Store(m.restingState())
	go m.watchIdle()
	return m
}

func (m *Manager) restingState() string {
	switch {
	case !Available(m.opt.ExeDir):
		return StateUnavailable
	case m.xml != "":
		return StateSleeping
	default:
		return StateOff
	}
}

// changed marks a new build state for the windows.
func (m *Manager) changed() {
	m.rev.Add(1)
	if m.opt.OnChange != nil {
		go m.opt.OnChange(m.Status())
	}
}

func (m *Manager) setState(s string) {
	if old, _ := m.state.Swap(s).(string); old != s && m.opt.OnChange != nil {
		go m.opt.OnChange(m.Status())
	}
}

// Status reads without waiting for a request in progress.
func (m *Manager) Status() Status {
	st, _ := m.state.Load().(string)
	msg, _ := m.errMsg.Load().(string)
	ver, _ := m.version.Load().(string)
	s := Status{State: st, Error: msg, Version: ver, HasBuild: st == StateSleeping || st == StateReady || st == StateStarting,
		Idle: int(m.opt.Idle.Seconds()), Rev: m.rev.Load()}
	if st == StateReady {
		left := m.opt.Idle - time.Since(time.Unix(0, m.lastUse.Load()))
		s.IdleLeft = max(0, int(left.Seconds()))
	}
	return s
}

// Load makes code the player's build: loaded now (the engine starts for it if
// needed) and kept for later.
func (m *Manager) Load(code string) (*View, error) {
	code = strings.TrimSpace(code)
	x, err := DecodeBuild(code)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.build, m.xml, m.savedStats, m.verify = saved{Code: code}, x, savedStats(x), nil
	var b Build
	if err := m.requestLocked(false, map[string]any{"op": "load", "xml": x, "check": m.checkNames()}, &b); err != nil {
		m.forgetLocked() // a build PoB cannot read is not kept
		return nil, err
	}
	m.verify = verifyOf(m.savedStats, b.Check)
	if err := writeSaved(m.opt.StorePath, m.build); err != nil {
		m.opt.Logf("pob: build.json: %v", err)
	}
	m.changed()
	return m.viewLocked(b), nil
}

// View is the kept build as it stands, nil without one.
func (m *Manager) View() (*View, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.xml == "" {
		return nil, nil
	}
	var b Build
	if err := m.requestLocked(true, map[string]any{"op": "summary"}, &b); err != nil {
		return nil, err
	}
	return m.viewLocked(b), nil
}

// SetMain picks the main skill: the group and its active skill, from 1.
func (m *Manager) SetMain(group, active int) (*View, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.xml == "" {
		return nil, ErrNoBuild
	}
	var b Build
	if err := m.requestLocked(true, map[string]any{"op": "main", "group": group, "active": active}, &b); err != nil {
		return nil, err
	}
	m.build.Group, m.build.Active = group, active
	m.save()
	m.changed()
	return m.viewLocked(b), nil
}

// Compare shows what an item (the game's Ctrl+C text, in English) would
// change, in every slot of the build it fits.
func (m *Manager) Compare(item string) (*Comparison, error) {
	return m.compare(item, false)
}

// CompareCraft works out an item written out by the craft window: at the
// quality it says, and with the base's own implicits when its text has none (a
// base picked by hand).
func (m *Manager) CompareCraft(item string) (*Comparison, error) {
	return m.compare(item, true)
}

func (m *Manager) compare(item string, craft bool) (*Comparison, error) {
	item = cleanItem(item)
	if item == "" {
		return nil, ErrNoItem
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.xml == "" {
		return nil, ErrNoBuild
	}
	var c Comparison
	if err := m.requestLocked(true, map[string]any{"op": "compare", "item": item, "craft": craft}, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Equip puts an item into a slot of the build (for a code that lacks it).
func (m *Manager) Equip(item, slot string) (*View, error) {
	item = cleanItem(item)
	if item == "" {
		return nil, ErrNoItem
	}
	return m.edit(map[string]any{"op": "equip", "item": item, "slot": slot})
}

// AddGroups adds skill groups the code lacks, one per entry.
func (m *Manager) AddGroups(groups [][]GemSpec) (*View, error) {
	return m.edit(map[string]any{"op": "addgroups", "groups": groups})
}

// edit changes the build and keeps the result as PoB saves it.
func (m *Manager) edit(req map[string]any) (*View, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.xml == "" {
		return nil, ErrNoBuild
	}
	var b Build
	if err := m.requestLocked(true, req, &b); err != nil {
		return nil, err
	}
	var exp struct {
		XML string `json:"xml"`
	}
	if err := m.requestLocked(true, map[string]any{"op": "export"}, &exp); err == nil && exp.XML != "" {
		m.xml = exp.XML
		m.build.Code, m.build.Edited, m.verify = EncodeBuild(exp.XML), true, nil
		m.save()
	} else if err != nil {
		m.opt.Logf("pob: export: %v", err)
	}
	m.changed()
	return m.viewLocked(b), nil
}

// Forget removes the build and stops the engine: the comparison is off.
func (m *Manager) Forget() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.forgetLocked()
}

// Close stops the engine (the build stays kept).
func (m *Manager) Close() {
	select {
	case <-m.done:
	default:
		close(m.done)
	}
	m.mu.Lock()
	m.killLocked()
	m.mu.Unlock()
}

func (m *Manager) forgetLocked() error {
	m.build, m.xml, m.savedStats, m.verify = saved{}, "", nil, nil
	m.killLocked()
	m.changed()
	return writeSaved(m.opt.StorePath, saved{})
}

func (m *Manager) save() {
	if err := writeSaved(m.opt.StorePath, m.build); err != nil {
		m.opt.Logf("pob: build.json: %v", err)
	}
}

func (m *Manager) viewLocked(b Build) *View {
	b.Check = nil
	return &View{Build: b, Verify: m.verify, CodeItems: itemCount(m.xml), Edited: m.build.Edited}
}

func (m *Manager) checkNames() []string {
	names := make([]string, 0, len(m.savedStats))
	for k := range m.savedStats {
		names = append(names, k)
	}
	return names
}

// requestLocked sends one request, starting the engine first when it is not
// running (restore: with the kept build loaded again), and reads the answer
// into out.
func (m *Manager) requestLocked(restore bool, req map[string]any, out any) error {
	m.lastUse.Store(time.Now().UnixNano())
	if m.cmd == nil {
		if err := m.startLocked(restore, fmt.Sprint(req["op"])); err != nil {
			m.errMsg.Store(err.Error())
			return err
		}
	}
	raw, err := m.sendLocked(req)
	if err != nil {
		m.errMsg.Store(err.Error())
		m.killLocked()
		return err
	}
	m.errMsg.Store("")
	m.lastUse.Store(time.Now().UnixNano())
	return decodeAnswer(raw, out)
}

func decodeAnswer(raw []byte, out any) error {
	var probe struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &probe) == nil && probe.Error != "" {
		return bridgeError(probe.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// startLocked starts the engine for the request op (logged, to tell what
// woke it); restore loads the kept build and main skill again.
func (m *Manager) startLocked(restore bool, op string) error {
	if !Available(m.opt.ExeDir) {
		return ErrUnavailable
	}
	m.setState(StateStarting)
	fail := func(err error) error {
		m.killLocked()
		return err
	}
	t0 := time.Now()
	dir, err := Files(m.opt.ExeDir, m.opt.CacheDir)
	if err != nil {
		return fail(err)
	}
	command := m.opt.Command
	if command == nil {
		command = selfCommand
	}
	cmd, err := command(dir)
	if err != nil {
		return fail(err)
	}
	hideConsole(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fail(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return fail(err)
	}
	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	go m.logEngine(stderr)
	m.cmd, m.in, m.out = cmd, in, bufio.NewReaderSize(outPipe, 1<<20)
	raw, err := m.readLocked()
	if err != nil {
		return fail(err)
	}
	var init struct {
		Version string `json:"version"`
	}
	if err := decodeAnswer(raw, &init); err != nil {
		return fail(err)
	}
	m.version.Store(init.Version)
	m.opt.Logf("pob: Path of Building %s started in %s (for %s)", init.Version, time.Since(t0).Round(time.Millisecond), op)
	if restore && m.xml != "" {
		raw, err := m.sendLocked(map[string]any{"op": "load", "xml": m.xml, "check": m.checkNames()})
		var b Build
		if err == nil {
			err = decodeAnswer(raw, &b)
		}
		if err != nil {
			return fail(fmt.Errorf("loading the kept build: %w", err))
		}
		if !m.build.Edited {
			m.verify = verifyOf(m.savedStats, b.Check)
		}
		if m.build.Group > 0 {
			if raw, err := m.sendLocked(map[string]any{"op": "main", "group": m.build.Group, "active": m.build.Active}); err != nil {
				return fail(err)
			} else if err := decodeAnswer(raw, nil); err != nil {
				m.build.Group, m.build.Active = 0, 0 // a group the build no longer has
			}
		}
	}
	m.setState(StateReady)
	return nil
}

func selfCommand(dir string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(exe, "-pob-engine", dir), nil
}

// logEngine keeps the bridge's own lines (errors with their trace) and drops
// PoB's prints.
func (m *Manager) logEngine(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "bridge: ") {
			m.opt.Logf("pob: %s", strings.TrimPrefix(line, "bridge: "))
		}
	}
}

func (m *Manager) readLocked() ([]byte, error) {
	for {
		line, err := m.out.ReadBytes('\n')
		if err != nil {
			return nil, fmt.Errorf("Path of Building stopped: %w", err)
		}
		if bytes.HasPrefix(line, []byte(answerMark)) {
			return bytes.TrimSpace(line[len(answerMark):]), nil
		}
	}
}

func (m *Manager) sendLocked(req any) ([]byte, error) {
	if m.in == nil {
		return nil, errors.New("Path of Building is not running")
	}
	b, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if _, err := m.in.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	return m.readLocked()
}

func (m *Manager) killLocked() {
	if m.in != nil {
		m.in.Close()
	}
	if m.cmd != nil && m.cmd.Process != nil {
		done := make(chan struct{})
		go func(c *exec.Cmd) { c.Wait(); close(done) }(m.cmd)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			m.cmd.Process.Kill()
			<-done
		}
	}
	m.cmd, m.in, m.out = nil, nil, nil
	m.setState(m.restingState())
}

func (m *Manager) watchIdle() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.done:
			return
		case <-t.C:
		}
		if st, _ := m.state.Load().(string); st != StateReady || time.Since(time.Unix(0, m.lastUse.Load())) < m.opt.Idle {
			continue
		}
		m.mu.Lock()
		if m.cmd != nil && time.Since(time.Unix(0, m.lastUse.Load())) >= m.opt.Idle {
			m.killLocked()
			m.opt.Logf("pob: Path of Building stopped after %s unused", m.opt.Idle)
		}
		m.mu.Unlock()
	}
}

// verifyOf counts the values PoB saved in the code that the engine matches
// (within half a point or 0.5%).
func verifyOf(saved map[string]string, check numbers) *Verify {
	v := &Verify{}
	for name, s := range saved {
		got, ok := check[name]
		if !ok {
			continue
		}
		want, err := strconv.ParseFloat(s, 64)
		if err != nil {
			continue
		}
		v.Values++
		if math.Abs(want-got) <= math.Max(0.5, math.Abs(want)*0.005) {
			v.Same++
		}
	}
	if v.Values == 0 {
		return nil
	}
	return v
}

// cleanItem trims a pasted item and gives it the game's line ends.
func cleanItem(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
