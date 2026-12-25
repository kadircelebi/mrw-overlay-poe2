//go:build linux && cgo

package pob

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	void *handle;
	void *L;
	void *(*newstate)(void);
	void (*openlibs)(void *L);
	int (*loadbuffer)(void *L, const char *buff, size_t sz, const char *name);
	int (*pcall)(void *L, int nargs, int nresults, int errfunc);
	void (*getfield)(void *L, int idx, const char *k);
	void (*pushlstring)(void *L, const char *s, size_t len);
	const char *(*tolstring)(void *L, int idx, size_t *len);
	void (*settop)(void *L, int idx);
	void (*close_fn)(void *L);
} mrw_lua;

static void mrw_lua_close(mrw_lua *m) {
	if (m == NULL) return;
	if (m->L != NULL && m->close_fn != NULL) {
		m->close_fn(m->L);
		m->L = NULL;
	}
	if (m->handle != NULL) {
		dlclose(m->handle);
		m->handle = NULL;
	}
	free(m);
}

static mrw_lua *mrw_lua_open(const char *soPath, char **errOut) {
	void *h = dlopen(soPath, RTLD_NOW | RTLD_GLOBAL);
	if (h == NULL) {
		const char *e = dlerror();
		*errOut = strdup(e != NULL ? e : "dlopen failed");
		return NULL;
	}
	mrw_lua *m = (mrw_lua *)calloc(1, sizeof(mrw_lua));
	if (m == NULL) {
		dlclose(h);
		*errOut = strdup("out of memory");
		return NULL;
	}
	m->handle = h;
	m->newstate = dlsym(h, "luaL_newstate");
	m->openlibs = dlsym(h, "luaL_openlibs");
	m->loadbuffer = dlsym(h, "luaL_loadbuffer");
	m->pcall = dlsym(h, "lua_pcall");
	m->getfield = dlsym(h, "lua_getfield");
	m->pushlstring = dlsym(h, "lua_pushlstring");
	m->tolstring = dlsym(h, "lua_tolstring");
	m->settop = dlsym(h, "lua_settop");
	m->close_fn = dlsym(h, "lua_close");
	if (!m->newstate || !m->openlibs || !m->loadbuffer || !m->pcall ||
		!m->getfield || !m->pushlstring || !m->tolstring || !m->settop) {
		*errOut = strdup("missing required Lua 5.1 / LuaJIT symbols");
		mrw_lua_close(m);
		return NULL;
	}
	m->L = m->newstate();
	if (m->L == NULL) {
		*errOut = strdup("luaL_newstate failed");
		mrw_lua_close(m);
		return NULL;
	}
	m->openlibs(m->L);
	return m;
}

static char *mrw_lua_pop_str(mrw_lua *m) {
	size_t len = 0;
	const char *s = m->tolstring(m->L, -1, &len);
	char *copy = NULL;
	if (s != NULL) {
		copy = (char *)malloc(len + 1);
		if (copy != NULL) {
			memcpy(copy, s, len);
			copy[len] = '\0';
		}
	}
	m->settop(m->L, -2);
	return copy != NULL ? copy : strdup("unknown lua error");
}

static int mrw_lua_run(mrw_lua *m, const char *name, const char *code, size_t codeLen, char **errOut) {
	int r = m->loadbuffer(m->L, code, codeLen, name);
	if (r != 0) {
		*errOut = mrw_lua_pop_str(m);
		return 1;
	}
	r = m->pcall(m->L, 0, 0, 0);
	if (r != 0) {
		*errOut = mrw_lua_pop_str(m);
		return 1;
	}
	return 0;
}

static int mrw_lua_call(mrw_lua *m, const char *fn, const char *arg, size_t argLen, char **outBuf, size_t *outLen) {
	const int luaGlobalsIndex = -10002;
	m->getfield(m->L, luaGlobalsIndex, fn);
	m->pushlstring(m->L, arg != NULL ? arg : "", argLen);
	int r = m->pcall(m->L, 1, 1, 0);
	size_t len = 0;
	const char *s = m->tolstring(m->L, -1, &len);
	if (s != NULL) {
		*outBuf = (char *)malloc(len + 1);
		if (*outBuf != NULL) {
			memcpy(*outBuf, s, len);
			(*outBuf)[len] = '\0';
			*outLen = len;
		}
	} else {
		*outBuf = NULL;
		*outLen = 0;
	}
	m->settop(m->L, -2);
	return r;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

// Lua wraps a native LuaJIT state loaded dynamically via dlopen.
type Lua struct {
	m *C.mrw_lua
}

func openLua() (*Lua, error) {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("LUAJIT_LIB")); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates, "libluajit-5.1.so.2", "libluajit-5.1.so", "libluajit-5.1.so.2.1")

	var lastErr string
	for _, lib := range candidates {
		cPath := C.CString(lib)
		var cErr *C.char
		m := C.mrw_lua_open(cPath, &cErr)
		C.free(unsafe.Pointer(cPath))
		if m != nil {
			return &Lua{m: m}, nil
		}
		if cErr != nil {
			lastErr = C.GoString(cErr)
			C.free(unsafe.Pointer(cErr))
		}
	}
	return nil, fmt.Errorf("LuaJIT not found (%s); install luajit (Arch/Fedora) or libluajit-5.1-2 (Ubuntu/Debian)", lastErr)
}

// Close releases the LuaJIT state and shared library handle.
func (l *Lua) Close() {
	if l != nil && l.m != nil {
		C.mrw_lua_close(l.m)
		l.m = nil
	}
}

// Run loads and runs a chunk of Lua source.
func (l *Lua) Run(name, code string) error {
	if l == nil || l.m == nil {
		return errors.New("lua state is closed")
	}
	cName := C.CString("=" + name)
	defer C.free(unsafe.Pointer(cName))
	var cCode *C.char
	if len(code) > 0 {
		cCode = C.CString(code)
		defer C.free(unsafe.Pointer(cCode))
	} else {
		cCode = C.CString("")
		defer C.free(unsafe.Pointer(cCode))
	}
	var cErr *C.char
	if C.mrw_lua_run(l.m, cName, cCode, C.size_t(len(code)), &cErr) != 0 {
		msg := "lua error"
		if cErr != nil {
			msg = C.GoString(cErr)
			C.free(unsafe.Pointer(cErr))
		}
		return errors.New(msg)
	}
	return nil
}

// Call calls the global function fn(arg) and returns its string result.
func (l *Lua) Call(fn, arg string) (string, error) {
	if l == nil || l.m == nil {
		return "", errors.New("lua state is closed")
	}
	cFn := C.CString(fn)
	defer C.free(unsafe.Pointer(cFn))
	cArg := C.CString(arg)
	defer C.free(unsafe.Pointer(cArg))

	var outBuf *C.char
	var outLen C.size_t
	rc := C.mrw_lua_call(l.m, cFn, cArg, C.size_t(len(arg)), &outBuf, &outLen)
	var out string
	if outBuf != nil {
		out = C.GoStringN(outBuf, C.int(outLen))
		C.free(unsafe.Pointer(outBuf))
	}
	if rc != 0 {
		if out == "" {
			out = "lua call failed"
		}
		return "", errors.New(out)
	}
	return out, nil
}
