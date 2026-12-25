//go:build windows && (amd64 || arm64)

package spellcheck

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Windows checks with ISpellChecker (Windows 8 and later), a COM object for
// each language, all on one thread of their own.

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidSpellCheckerFactory = guid{0x7ab36653, 0x1796, 0x484b, [8]byte{0xbd, 0xfa, 0xe7, 0x4f, 0x1d, 0xb7, 0xc1, 0xdc}}
	iidSpellCheckerFactory   = guid{0x8e018a9d, 0x2415, 0x4677, [8]byte{0xbf, 0x08, 0x79, 0x4e, 0xa6, 0x1f, 0x94, 0xbb}}

	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

// The methods' indexes in their vtables: IUnknown has 3.
const (
	vtRelease = 2

	vtFactoryLanguages = 3 // get_SupportedLanguages
	vtFactoryCreate    = 5 // CreateSpellChecker

	vtCheckerCheck   = 4
	vtCheckerSuggest = 5
	vtCheckerAdd     = 6

	vtEnumNext = 3 // of IEnumString and IEnumSpellingError

	vtErrorStart  = 3 // get_StartIndex
	vtErrorLength = 4 // get_Length
	vtErrorAction = 5 // get_CorrectiveAction

	actionSuggest = 1 // CORRECTIVE_ACTION_GET_SUGGESTIONS
	actionReplace = 2 // CORRECTIVE_ACTION_REPLACE

	coinitMultithreaded = 0
	clsctxInprocServer  = 1
)

// word reads the i-th word at p, a COM object's memory.
func word(p uintptr, i int) uintptr {
	return (*[1 << 16]uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&p)))[i]
}

// call calls the i-th method of a COM object. Pointers converted to uintptr in
// the call stay valid until it returns (go:uintptrescapes).
//
//go:uintptrescapes
func call(obj uintptr, i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(word(word(obj, 0), i), append([]uintptr{obj}, args...)...)
	return r
}

func hresult(what string, hr uintptr) error {
	if int32(uint32(hr)) >= 0 {
		return nil
	}
	return fmt.Errorf("spellcheck: %s: %#x", what, uint32(hr))
}

// takeString copies a string that COM allocated, and frees it.
func takeString(p uintptr) string {
	defer procCoTaskMemFree.Call(p)
	var units []uint16
	for q := *(*unsafe.Pointer)(unsafe.Pointer(&p)); ; q = unsafe.Add(q, 2) {
		u := *(*uint16)(q)
		if u == 0 {
			return syscall.UTF16ToString(units)
		}
		units = append(units, u)
	}
}

// takeStrings reads an IEnumString, and releases it.
func takeStrings(enum uintptr) (out []string) {
	if enum == 0 {
		return nil
	}
	defer call(enum, vtRelease)
	for {
		var s uintptr
		var n uint32
		if hr := call(enum, vtEnumNext, 1, uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&n))); hr != 0 || n == 0 || s == 0 {
			return out
		}
		out = append(out, takeString(s))
	}
}

type winSystem struct {
	jobs chan func()
	quit chan struct{}
	done chan struct{}
	stop sync.Once

	// The thread's.
	factory  uintptr
	checkers map[string]uintptr
}

func open() (system, error) {
	s := &winSystem{jobs: make(chan func()), quit: make(chan struct{}), done: make(chan struct{}), checkers: map[string]uintptr{}}
	ready := make(chan error, 1)
	go s.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return s, nil
}

// run is the thread the objects live on.
func (s *winSystem) run(ready chan<- error) {
	defer close(s.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if err := hresult("CoInitializeEx", hr); err != nil {
		ready <- err
		return
	}
	defer procCoUninitialize.Call()
	hr, _, _ = procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidSpellCheckerFactory)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidSpellCheckerFactory)), uintptr(unsafe.Pointer(&s.factory)))
	if err := hresult("no checker", hr); err != nil {
		ready <- fmt.Errorf("%w: %w", err, errors.ErrUnsupported)
		return
	}
	defer func() {
		for _, c := range s.checkers {
			call(c, vtRelease)
		}
		call(s.factory, vtRelease)
	}()
	ready <- nil
	for {
		select {
		case fn := <-s.jobs:
			fn()
		case <-s.quit:
			return
		}
	}
}

// do runs fn on the thread, and waits for it.
func (s *winSystem) do(fn func() error) error {
	done := make(chan error, 1)
	select {
	case s.jobs <- func() { done <- fn() }:
		return <-done
	case <-s.done:
		return ErrClosed
	}
}

func (s *winSystem) close() {
	s.stop.Do(func() { close(s.quit) })
	<-s.done
}

func (s *winSystem) languages() (all, user []string, err error) {
	err = s.do(func() error {
		var enum uintptr
		if err := hresult("languages", call(s.factory, vtFactoryLanguages, uintptr(unsafe.Pointer(&enum)))); err != nil {
			return err
		}
		all = takeStrings(enum)
		return nil
	})
	return all, match(userLanguages(), all), err
}

// userLanguages returns the languages of the user's settings, preferred first.
func userLanguages() []string {
	key, _ := syscall.UTF16PtrFromString(`Control Panel\International\User Profile`)
	name, _ := syscall.UTF16PtrFromString("Languages")
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, key, 0, syscall.KEY_READ, &h) != nil {
		return nil
	}
	defer syscall.RegCloseKey(h)
	buf := make([]uint16, 4096)
	size, typ := uint32(len(buf)*2), uint32(0)
	if syscall.RegQueryValueEx(h, name, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || typ != syscall.REG_MULTI_SZ {
		return nil
	}
	return multiString(buf[:size/2])
}

// multiString splits strings that each end in a NUL, up to an empty one.
func multiString(units []uint16) (out []string) {
	start := 0
	for i, u := range units {
		if u != 0 {
			continue
		}
		if i == start {
			break
		}
		out = append(out, syscall.UTF16ToString(units[start:i]))
		start = i + 1
	}
	return out
}

// checker returns the checker of a language, made at its first use.
func (s *winSystem) checker(language string) (uintptr, error) {
	if c := s.checkers[language]; c != 0 {
		return c, nil
	}
	l, err := syscall.UTF16PtrFromString(language)
	if err != nil {
		return 0, err
	}
	var c uintptr
	if err := hresult(language, call(s.factory, vtFactoryCreate, uintptr(unsafe.Pointer(l)), uintptr(unsafe.Pointer(&c)))); err != nil {
		return 0, err
	}
	s.checkers[language] = c
	return c, nil
}

// withWord runs fn with the checker of a language and a string for it.
func (s *winSystem) withWord(text, language string, fn func(checker, text uintptr) error) error {
	p, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	return s.do(func() error {
		c, err := s.checker(language)
		if err != nil {
			return err
		}
		defer runtime.KeepAlive(p)
		return fn(c, uintptr(unsafe.Pointer(p)))
	})
}

func (s *winSystem) check(ctx context.Context, text []rune, language string) (out []Range, err error) {
	clean := make([]rune, len(text))
	for i, r := range text {
		if r == 0 {
			r = ' '
		}
		clean[i] = r
	}
	at := utf16Map(clean)
	err = s.withWord(string(clean), language, func(checker, p uintptr) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var enum uintptr
		if err := hresult("Check", call(checker, vtCheckerCheck, p, uintptr(unsafe.Pointer(&enum)))); err != nil {
			return err
		}
		defer call(enum, vtRelease)
		for {
			var e uintptr
			if hr := call(enum, vtEnumNext, uintptr(unsafe.Pointer(&e))); hr != 0 || e == 0 {
				return hresult("Next", hr)
			}
			var start, length, action uint32
			call(e, vtErrorStart, uintptr(unsafe.Pointer(&start)))
			call(e, vtErrorLength, uintptr(unsafe.Pointer(&length)))
			call(e, vtErrorAction, uintptr(unsafe.Pointer(&action)))
			call(e, vtRelease)
			// Deleting is for a word written twice, which is no misspelling.
			if action != actionSuggest && action != actionReplace {
				continue
			}
			if r, ok := runeRange(at, int(start), int(length)); ok {
				out = append(out, r)
			}
		}
	})
	return out, err
}

func (s *winSystem) suggest(_ context.Context, word, language string) (out []string, err error) {
	err = s.withWord(word, language, func(checker, p uintptr) error {
		var enum uintptr
		if err := hresult("Suggest", call(checker, vtCheckerSuggest, p, uintptr(unsafe.Pointer(&enum)))); err != nil {
			return err
		}
		out = takeStrings(enum)
		return nil
	})
	return out, err
}

func (s *winSystem) learn(word, language string) error {
	return s.withWord(word, language, func(checker, p uintptr) error {
		return hresult("Add", call(checker, vtCheckerAdd, p))
	})
}
