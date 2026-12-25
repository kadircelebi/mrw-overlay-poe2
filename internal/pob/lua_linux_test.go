//go:build linux && cgo

package pob

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLuaJITRunAndCall(t *testing.T) {
	l, err := openLua()
	if err != nil {
		t.Skipf("LuaJIT not installed on host: %v", err)
	}
	defer l.Close()

	if err := l.Run("test", `function __test(s) return "ok:" .. s end`); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	got, err := l.Call("__test", "poe2")
	if err != nil {
		t.Fatalf("Call failed: %v", err)
	}
	if got != "ok:poe2" {
		t.Fatalf("Call = %q, want %q", got, "ok:poe2")
	}
	if _, err := l.Call("missing_fn", "x"); err == nil {
		t.Fatal("expected error calling missing function")
	}
}

func TestPoBBootShimAndUTF8(t *testing.T) {
	l, err := openLua()
	if err != nil {
		t.Skipf("LuaJIT not installed on host: %v", err)
	}
	defer l.Close()

	if err := l.Run("boot", pobBootLua); err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "pob_header.lua")
	if err := os.WriteFile(tmp, []byte("#@\nreturn 42\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `function __check(path)
		local v = dofile(path)
		local utf8 = require("lua-utf8")
		local nextPos = utf8.next("a\xc3\xa9b", 2, 1)
		return tostring(v) .. ":" .. tostring(nextPos) .. ":" .. utf8.reverse("ab")
	end`
	if err := l.Run("check", script); err != nil {
		t.Fatalf("Run check failed: %v", err)
	}
	got, err := l.Call("__check", tmp)
	if err != nil {
		t.Fatalf("Call __check failed: %v", err)
	}
	if got != "42:4:ba" {
		t.Fatalf("__check = %q, want %q", got, "42:4:ba")
	}
}
