//go:build linux && cgo

package pob

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// RunEngine is the app's child process mode (-pob-engine): runs Path of
// Building from dir (src and runtime) in native Linux LuaJIT, one JSON
// request per line on stdin, one marked answer per line on stdout.
func RunEngine(dir string) int {
	runtime.LockOSThread()
	if err := runEngine(dir); err != nil {
		fmt.Fprintln(os.Stderr, "bridge: engine:", err)
		return 1
	}
	return 0
}

func runEngine(dir string) error {
	srcDir := filepath.Join(dir, "src")
	if _, err := os.Stat(filepath.Join(srcDir, "HeadlessWrapper.lua")); err != nil {
		if _, errRoot := os.Stat(filepath.Join(dir, "HeadlessWrapper.lua")); errRoot == nil {
			srcDir = dir
		}
	}
	if err := os.Chdir(srcDir); err != nil {
		return err
	}
	l, err := openLua()
	if err != nil {
		return err
	}
	defer l.Close()

	if err := l.Run("boot", pobBootLua); err != nil {
		return err
	}
	if err := l.Run("bridge", bridgeLua); err != nil {
		return err
	}
	out := bufio.NewWriter(os.Stdout)
	call := func(req string) {
		res, err := l.Call("__bridge", req)
		if err != nil {
			b, _ := json.Marshal(map[string]string{"error": err.Error()})
			res = string(b)
		}
		_, _ = out.WriteString(answerMark)
		_, _ = out.WriteString(res)
		_ = out.WriteByte('\n')
		_ = out.Flush()
	}
	call(`{"op":"init"}`)
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 64<<20)
	for in.Scan() {
		call(in.Text())
	}
	return in.Err()
}

func hideConsole(*exec.Cmd) {}

const pobBootLua = `package.path = "../runtime/lua/?.lua;../runtime/lua/?/init.lua;./lua/?.lua;./lua/?/init.lua;" .. package.path
package.cpath = "../runtime/?.so;./?.so;" .. package.cpath
arg = {} -- the lua interpreter's command-line table; PoB reads it

-- PoB Lua scripts begin with a "#@" marker on line 1, which PoB's patched
-- Windows lua51.dll skips but standard Linux LuaJIT rejects. Strip the first
-- "#" line (preserving the newline) so line numbers stay accurate.
local _orig_loadfile = loadfile
function loadfile(fname, ...)
	if type(fname) ~= "string" then
		return _orig_loadfile(fname, ...)
	end
	local f, err = io.open(fname, "rb")
	if not f then
		return nil, err
	end
	local s = f:read("*a")
	f:close()
	if s:sub(1, 1) == "#" then
		s = s:gsub("^#[^\r\n]*", "")
	end
	return loadstring(s, "@" .. fname)
end

function dofile(fname)
	local fn, err = loadfile(fname)
	if not fn then
		error(err, 2)
	end
	return fn()
end

-- Provide a lightweight lua-utf8 fallback when luautf8.so is not installed.
if not pcall(require, "lua-utf8") then
	package.preload["lua-utf8"] = function()
		local u = {}
		function u.next(s, i, n)
			i = i or 1
			n = n or 1
			local len = #s
			if n == 0 then return i end
			if n > 0 then
				for _ = 1, n do
					if i > len then return nil end
					local b = s:byte(i)
					if not b then return nil end
					if b < 0x80 then i = i + 1
					elseif b < 0xE0 then i = i + 2
					elseif b < 0xF0 then i = i + 3
					else i = i + 4 end
				end
				if i <= len + 1 then return i end
				return nil
			end
			for _ = 1, -n do
				if i <= 1 then return nil end
				i = i - 1
				while i > 1 do
					local b = s:byte(i)
					if b < 0x80 or b >= 0xC0 then break end
					i = i - 1
				end
			end
			return i
		end
		return setmetatable(u, { __index = string })
	end
end`
