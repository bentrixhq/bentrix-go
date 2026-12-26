// Package engine is Bentrix's engine in your own Go process, through its C ABI
// (crates/bentrix-ffi/include/bentrix.h), and its Gym - a client of Bentrix's own environment
// (env_make, env_reset, env_step), the one every language reaches.
//
// Build with the library's folder on the linker's path: CGO_LDFLAGS="-L<dir>" and, at run time,
// LD_LIBRARY_PATH (or the system's equivalent). A Local's calls are made one at a time, from any goroutine.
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
	"runtime"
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

// onOneThread runs f with this goroutine held to its thread: a failure's words (bx_last_error) are the
// thread's it failed on, and Go moves a goroutine between two calls as it likes.
func onOneThread(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	f()
}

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
	var said string
	onOneThread(func() { said, err = take(C.bx_link_open(k, nil)) })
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

// Local is an embedded Bentrix over a workspace and its recordings. The engine keeps a session to the
// thread that opened it, and Go moves a goroutine between threads: every call is made on one thread of
// this Local's own, whichever goroutine asks for it.
type Local struct {
	s    *C.BxSession
	mu   sync.Mutex
	work chan func()
}

// on runs f on the session's own thread and waits for it; a closed session is refused.
func (l *Local) on(f func()) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.work == nil {
		return &Error{"the session is closed"}
	}
	done := make(chan struct{})
	l.work <- func() {
		defer close(done)
		f()
	}
	<-done
	return nil
}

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
	l := &Local{work: make(chan func())}
	go func(work chan func()) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		for f := range work {
			f()
		}
	}(l.work)
	var refused error
	if err := l.on(func() {
		if l.s = C.bx_open(ws, st, client); l.s == nil {
			refused = lastError()
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		l.Close()
		return nil, refused
	}
	return l, nil
}

// Close persists the workspace and lets it go.
func (l *Local) Close() {
	_ = l.on(func() {
		if l.s != nil {
			C.bx_close(l.s)
			l.s = nil
		}
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.work != nil {
		close(l.work)
		l.work = nil
	}
}

// ask makes one call answering text on the session's thread and reads its JSON object.
func (l *Local) ask(call func() *C.char) (map[string]any, error) {
	var text string
	var err error
	if closed := l.on(func() { text, err = take(call()) }); closed != nil {
		return nil, closed
	}
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// do makes one call answering 0 for done on the session's thread.
func (l *Local) do(call func() C.int) error {
	var err error
	if closed := l.on(func() {
		if call() != 0 {
			err = lastError()
		}
	}); closed != nil {
		return closed
	}
	return err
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
	return l.ask(func() *C.char { return C.bx_call(l.s, t, a) })
}

// Read reads one resource by its catalogue name, its template's variables (nil for none).
func (l *Local) Read(resource string, vars map[string]string) (map[string]any, error) {
	if vars == nil {
		vars = map[string]string{}
	}
	raw, _ := json.Marshal(vars)
	r, v := cstr(resource), cstr(string(raw))
	defer C.free(unsafe.Pointer(r))
	defer C.free(unsafe.Pointer(v))
	return l.ask(func() *C.char { return C.bx_read(l.s, r, v) })
}

// Arm arms a workbench's engine (its venue over its recording).
func (l *Local) Arm(bench string) error {
	b := cstr(bench)
	defer C.free(unsafe.Pointer(b))
	return l.do(func() C.int { return C.bx_arm(l.s, b, 20000) })
}

// Advance advances a workbench to toMs on its clock, as Play would; where it stands.
func (l *Local) Advance(bench string, toMs int64) (int64, error) {
	b := cstr(bench)
	defer C.free(unsafe.Pointer(b))
	var reached C.int64_t
	if err := l.do(func() C.int { return C.bx_advance(l.s, b, C.int64_t(toMs), &reached) }); err != nil {
		return 0, err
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
	var err error
	onOneThread(func() {
		if C.bx_make_tape(d, &ws, &st) != 0 {
			err = lastError()
		}
	})
	if err != nil {
		return "", "", err
	}
	w, _ := take(ws)
	s, _ := take(st)
	return w, s, nil
}
