//go:build darwin && !ios

package spellcheck

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

// macOS checks with NSSpellChecker, which is the main thread's: texts are
// checked in the background with its asynchronous request, and words are looked
// up on the main thread.

const (
	appKitPath = "/System/Library/Frameworks/AppKit.framework/AppKit"
	objcPath   = "/usr/lib/libobjc.A.dylib"

	checkingTypeSpelling = 1 << 1 // NSTextCheckingTypeSpelling
)

type nsRange struct{ Location, Length uint }

var (
	macOnce     sync.Once
	macErr      error
	poolPush    uintptr
	poolPop     uintptr
	orthography objc.ID // NSTextCheckingOrthographyKey
)

func sel(name string) objc.SEL  { return objc.RegisterName(name) }
func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func loadAppKit() error {
	macOnce.Do(func() {
		kit, err := purego.Dlopen(appKitPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macErr = fmt.Errorf("spellcheck: %w", err)
			return
		}
		lib, err := purego.Dlopen(objcPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macErr = fmt.Errorf("spellcheck: %w", err)
			return
		}
		poolPush, _ = purego.Dlsym(lib, "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(lib, "objc_autoreleasePoolPop")
		key, err := purego.Dlsym(kit, "NSTextCheckingOrthographyKey")
		if err != nil {
			macErr = fmt.Errorf("spellcheck: %w: %w", err, errors.ErrUnsupported)
			return
		}
		orthography = **(**objc.ID)(unsafe.Pointer(&key))
	})
	return macErr
}

// withPool runs fn in an autorelease pool, on one thread.
func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, _, _ := purego.SyscallN(poolPush)
	defer purego.SyscallN(poolPop, p)
	fn()
}

// nsString returns an autoreleased NSString.
func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	return class("NSString").Send(sel("stringWithUTF8String:"), &b[0])
}

func goStrings(list objc.ID) (out []string) {
	if list == 0 {
		return nil
	}
	for i := range objc.Send[uint](list, sel("count")) {
		out = append(out, objc.Send[string](objc.Send[objc.ID](list, sel("objectAtIndex:"), i), sel("UTF8String")))
	}
	return out
}

type macSystem struct {
	quit chan struct{}
	stop sync.Once
	// tag is the document the texts belong to.
	tag int
}

func open() (system, error) {
	if err := loadAppKit(); err != nil {
		return nil, err
	}
	return &macSystem{quit: make(chan struct{})}, nil
}

// onMain runs fn on the main thread with the checker, and waits for it, but not
// past ctx or the closing.
func (s *macSystem) onMain(ctx context.Context, fn func(checker objc.ID)) error {
	done := make(chan struct{})
	mygo.RunOnMain(func() {
		defer close(done)
		withPool(func() { fn(class("NSSpellChecker").Send(sel("sharedSpellChecker"))) })
	})
	return s.wait(ctx, done)
}

func (s *macSystem) wait(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-s.quit:
		return ErrClosed
	}
}

func (s *macSystem) close() {
	s.stop.Do(func() {
		close(s.quit)
		mygo.RunOnMain(func() {
			if s.tag != 0 {
				withPool(func() {
					class("NSSpellChecker").Send(sel("sharedSpellChecker")).Send(sel("closeSpellDocumentWithTag:"), s.tag)
				})
			}
		})
	})
}

func (s *macSystem) languages() (all, user []string, err error) {
	// The result is passed on, as a wait given up leaves the work running.
	type lists struct{ all, user []string }
	got := make(chan lists, 1)
	err = s.onMain(context.Background(), func(checker objc.ID) {
		s.tag = objc.Send[int](class("NSSpellChecker"), sel("uniqueSpellDocumentTag"))
		got <- lists{
			goStrings(checker.Send(sel("availableLanguages"))),
			goStrings(checker.Send(sel("userPreferredLanguages"))),
		}
	})
	if err != nil {
		return nil, nil, err
	}
	l := <-got
	return l.all, match(l.user, l.all), nil
}

func (s *macSystem) check(ctx context.Context, text []rune, language string) ([]Range, error) {
	at := utf16Map(text)
	found := make(chan []Range, 1)
	blk := objc.NewBlock(func(_ objc.Block, _ int, results, _ objc.ID, _ int) {
		var out []Range
		withPool(func() {
			for i := range objc.Send[uint](results, sel("count")) {
				r := objc.Send[nsRange](objc.Send[objc.ID](results, sel("objectAtIndex:"), i), sel("range"))
				if w, ok := runeRange(at, int(r.Location), int(r.Length)); ok {
					out = append(out, w)
				}
			}
		})
		found <- out
	})
	// The request keeps a copy of its own.
	err := s.onMain(ctx, func(checker objc.ID) {
		defer blk.Release()
		how := class("NSOrthography").Send(sel("defaultOrthographyForLanguage:"), nsString(tag(language)))
		options := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"), how, orthography)
		checker.Send(sel("requestCheckingOfString:range:types:options:inSpellDocumentWithTag:completionHandler:"),
			nsString(string(text)), nsRange{0, uint(len(at) - 1)}, uint64(checkingTypeSpelling), options, s.tag, blk)
	})
	if err != nil {
		return nil, err
	}
	select {
	case out := <-found:
		return out, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.quit:
		return nil, ErrClosed
	}
}

func (s *macSystem) suggest(ctx context.Context, word, language string) ([]string, error) {
	got := make(chan []string, 1)
	err := s.onMain(ctx, func(checker objc.ID) {
		got <- goStrings(checker.Send(sel("guessesForWordRange:inString:language:inSpellDocumentWithTag:"),
			nsRange{0, uint(len(utf16Map([]rune(word))) - 1)}, nsString(word), nsString(language), s.tag))
	})
	if err != nil {
		return nil, err
	}
	return <-got, nil
}

func (s *macSystem) learn(word, _ string) error {
	return s.onMain(context.Background(), func(checker objc.ID) { checker.Send(sel("learnWord:"), nsString(word)) })
}
