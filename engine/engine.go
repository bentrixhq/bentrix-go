// Package engine is Bentrix's engine in your own Go process, through its C ABI
// (crates/bentrix-ffi/include/bentrix.h), and its Gym - a client of Bentrix's own environment
// (env_make, env_reset, env_step), the one every language reaches.
//
// Build with the library's folder on the linker's path: CGO_LDFLAGS="-L<dir>" and, at run time,
// LD_LIBRARY_PATH (or the system's equivalent). A Local is used from one goroutine at a time.
package engine

/*
#cgo CFLAGS: -I${SRCDIR}/../include -I${SRCDIR}/../../../crates/bentrix-ffi/include
#cgo LDFLAGS: -lbentrix
#include <stdlib.h>
#include "bentrix.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/bentrixhq/bentrix-go"
)

// Error is a refusal or a failure, in Bentrix's own words.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func lastError() error { return &Error{C.GoString(C.bx_last_error())} }

func cstr(s string) *C.char { return C.CString(s) }

func take(p *C.char) (string, error) {
	if p == nil {
		return "", lastError()
	}
	defer C.bx_free(p)
	return C.GoString(p), nil
}

var linkMu sync.Mutex
var links = map[uint64]struct{}{}

func init() { bentrix.LinkOpener = LinkOpen }

// LinkOpen opens the link of a key for another computer (bxr_...) through the engine library: the loopback address that is Bentrix's MCP door as that key's row, and the
// bearer of this process alone to present to it. The link is dialled at the first request, through BENTRIX_AGENT_HOST when it is set, else the relay. Importing this package
// makes bentrix.Connect carry such keys; LinkClose lets a door go.
func LinkOpen(key string) (url, token string, err error) {
	k := cstr(key)
	defer C.free(unsafe.Pointer(k))
	said, err := take(C.bx_link_open(k, nil))
	if err != nil {
		return "", "", err
	}
	var d struct {
		ID    uint64 `json:"id"`
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(said), &d); err != nil {
		return "", "", err
	}
	linkMu.Lock()
	links[d.ID] = struct{}{}
	linkMu.Unlock()
	return d.URL, d.Token, nil
}

// LinkClose lets go of every door LinkOpen opened.
func LinkClose() {
	linkMu.Lock()
	defer linkMu.Unlock()
	for id := range links {
		C.bx_link_close(C.uint64_t(id))
		delete(links, id)
	}
}

// Local is an embedded Bentrix over a workspace and its recordings.
type Local struct{ s *C.BxSession }

// Open opens workspace (yours when "") and its recordings (yours when ""). A window or a --serve
// already on the workspace refuses it by name.
func Open(workspace, store string) (*Local, error) {
	if err := refuseAnotherInterface(); err != nil {
		return nil, err
	}
	var ws, st *C.char
	if workspace != "" {
		ws = cstr(workspace)
		defer C.free(unsafe.Pointer(ws))
	}
	if store != "" {
		st = cstr(store)
		defer C.free(unsafe.Pointer(st))
	}
	client := cstr("Go")
	defer C.free(unsafe.Pointer(client))
	s := C.bx_open(ws, st, client)
	if s == nil {
		return nil, lastError()
	}
	return &Local{s}, nil
}

// Close persists the workspace and lets it go.
func (l *Local) Close() {
	if l.s != nil {
		C.bx_close(l.s)
		l.s = nil
	}
}

// Call calls one tool by name with args (any JSON-able value; nil for none) and decodes its answer.
func (l *Local) Call(tool string, args any) (map[string]any, error) {
	var a *C.char
	if args != nil {
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		a = cstr(string(raw))
		defer C.free(unsafe.Pointer(a))
	}
	t := cstr(tool)
	defer C.free(unsafe.Pointer(t))
	text, err := take(C.bx_call(l.s, t, a))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal([]byte(text), &out)
}

// Read reads one resource by its catalogue name, its template's variables.
func (l *Local) Read(resource string, vars map[string]string) (map[string]any, error) {
	raw, _ := json.Marshal(vars)
	r, v := cstr(resource), cstr(string(raw))
	defer C.free(unsafe.Pointer(r))
	defer C.free(unsafe.Pointer(v))
	text, err := take(C.bx_read(l.s, r, v))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal([]byte(text), &out)
}

// Arm arms a workbench's engine (its venue over its recording).
func (l *Local) Arm(bench string) error {
	b := cstr(bench)
	defer C.free(unsafe.Pointer(b))
	if C.bx_arm(l.s, b, 20000) != 0 {
		return lastError()
	}
	return nil
}

// Advance advances a workbench to toMs on its clock, as Play would; where it stands.
func (l *Local) Advance(bench string, toMs int64) (int64, error) {
	b := cstr(bench)
	defer C.free(unsafe.Pointer(b))
	var reached C.int64_t
	if C.bx_advance(l.s, b, C.int64_t(toMs), &reached) != 0 {
		return 0, lastError()
	}
	return int64(reached), nil
}

// Book reads a workbench's open positions and pending orders.
func (l *Local) Book(bench string) (map[string]any, error) {
	p := strings.Split(strings.TrimPrefix(bench, "bentrix://"), "/")
	if len(p) < 4 {
		return nil, errors.New("not a workbench: " + bench)
	}
	return l.Read("trade_book", map[string]string{"home": p[0], "owner": p[1], "bench": p[3]})
}

// Version is the build of the engine loaded.
func Version() string { return C.GoString(C.bx_version()) }

// ABI is the engine's interface this package speaks (bx_abi): a library
// of another one is refused before bx_open, in a sentence naming both.
const ABI = 2

// refuseAnotherInterface refuses, in words, unless the library speaks ABI. A library from before bx_abi (0.1.382)
// does not link with this package at all.
func refuseAnotherInterface() error {
	have := int(C.bx_abi())
	if have == ABI {
		return nil
	}
	update := "update this package"
	if have < ABI {
		update = "update Bentrix"
	}
	return &Error{fmt.Sprintf("Bentrix's engine library speaks interface %d (Bentrix %s) and this package speaks %d: %s.", have, Version(), ABI, update)}
}

// IntervalMs is an interval's length in ms (M1, H4, D1); 0 for one with no fixed length.
func IntervalMs(label string) int64 {
	l := cstr(label)
	defer C.free(unsafe.Pointer(l))
	return int64(C.bx_interval_ms(l))
}

// MakeTape writes the CI tape into directory and answers its workspace and store.
func MakeTape(directory string) (string, string, error) {
	d := cstr(directory)
	defer C.free(unsafe.Pointer(d))
	var ws, st *C.char
	if C.bx_make_tape(d, &ws, &st) != 0 {
		return "", "", lastError()
	}
	w, _ := take(ws)
	s, _ := take(st)
	return w, s, nil
}
