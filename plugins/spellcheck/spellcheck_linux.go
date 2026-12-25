//go:build linux && !android && (amd64 || arm64 || loong64)

package spellcheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Linux checks with Enchant 2, which GNOME's and other apps use over Hunspell's
// and others' dictionaries. It is loaded at run time and checks words, so the
// words of a text are found here.

var (
	enchantOnce sync.Once
	enchantErr  error

	enchantBrokerInit         func() uintptr
	enchantBrokerFree         func(broker uintptr)
	enchantBrokerRequestDict  func(broker uintptr, tag string) uintptr
	enchantBrokerFreeDict     func(broker, dict uintptr)
	enchantBrokerListDicts    func(broker, fn, data uintptr)
	enchantDictCheck          func(dict uintptr, word *byte, n int) int32
	enchantDictSuggest        func(dict uintptr, word *byte, n int, count *uintptr) uintptr
	enchantDictFreeStringList func(dict, list uintptr)
	enchantDictAdd            func(dict uintptr, word *byte, n int)

	// describe is Enchant's EnchantDictDescribeFn: listed gets the tags, under
	// listing.
	describe uintptr
	listing  sync.Mutex
	listed   []string
)

func loadEnchant() error {
	enchantOnce.Do(func() {
		lib, err := purego.Dlopen("libenchant-2.so.2", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			enchantErr = fmt.Errorf("spellcheck: %w: %w", err, errors.ErrUnsupported)
			return
		}
		for _, f := range []struct {
			fn   any
			name string
		}{
			{&enchantBrokerInit, "enchant_broker_init"},
			{&enchantBrokerFree, "enchant_broker_free"},
			{&enchantBrokerRequestDict, "enchant_broker_request_dict"},
			{&enchantBrokerFreeDict, "enchant_broker_free_dict"},
			{&enchantBrokerListDicts, "enchant_broker_list_dicts"},
			{&enchantDictCheck, "enchant_dict_check"},
			{&enchantDictSuggest, "enchant_dict_suggest"},
			{&enchantDictFreeStringList, "enchant_dict_free_string_list"},
			{&enchantDictAdd, "enchant_dict_add"},
		} {
			sym, err := purego.Dlsym(lib, f.name)
			if err != nil {
				enchantErr = fmt.Errorf("spellcheck: %w: %w", err, errors.ErrUnsupported)
				return
			}
			purego.RegisterFunc(f.fn, sym)
		}
		describe = purego.NewCallback(func(tag, name, desc, file, data uintptr) uintptr {
			listed = append(listed, cString(tag))
			return 0
		})
	})
	return enchantErr
}

// cString copies the C string at p.
func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var b []byte
	for q := *(*unsafe.Pointer)(unsafe.Pointer(&p)); *(*byte)(q) != 0; q = unsafe.Add(q, 1) {
		b = append(b, *(*byte)(q))
	}
	return string(b)
}

// enchant is a broker, which one goroutine uses at a time.
type enchant struct {
	mu     sync.Mutex
	broker uintptr
	dicts  map[string]uintptr
}

func open() (system, error) {
	if err := loadEnchant(); err != nil {
		return nil, err
	}
	b := enchantBrokerInit()
	if b == 0 {
		return nil, errors.New("spellcheck: no Enchant broker")
	}
	return &enchant{broker: b, dicts: map[string]uintptr{}}, nil
}

func (e *enchant) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.broker == 0 {
		return
	}
	for _, d := range e.dicts {
		enchantBrokerFreeDict(e.broker, d)
	}
	enchantBrokerFree(e.broker)
	e.broker, e.dicts = 0, nil
}

func (e *enchant) languages() (all, user []string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	listing.Lock()
	listed = nil
	enchantBrokerListDicts(e.broker, describe, 0)
	all, listed = listed, nil
	listing.Unlock()
	slices.Sort(all)
	all = slices.Compact(all)
	// As gettext reads them: LANGUAGE is a list, the others one locale.
	want := strings.Split(os.Getenv("LANGUAGE"), ":")
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			want = append(want, v)
			break
		}
	}
	return all, match(want, all), nil
}

// with runs fn with the dictionary of a language and the bytes of a word.
func (e *enchant) with(word, language string, fn func(dict uintptr, word *byte, n int) error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.broker == 0 {
		return ErrClosed
	}
	if word == "" {
		return nil
	}
	d := e.dicts[language]
	if d == 0 {
		if d = enchantBrokerRequestDict(e.broker, language); d == 0 {
			return fmt.Errorf("spellcheck: no dictionary for %s", language)
		}
		e.dicts[language] = d
	}
	b := []byte(word)
	defer runtime.KeepAlive(b)
	return fn(d, &b[0], len(b))
}

func (e *enchant) check(ctx context.Context, text []rune, language string) (out []Range, err error) {
	for _, w := range words(text) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := string(text[w.Start:w.End])
		if scriptOf(text[w.Start:w.End]) != languageScript(language) {
			continue
		}
		err := e.with(strings.ReplaceAll(s, "’", "'"), language, func(d uintptr, p *byte, n int) error {
			if enchantDictCheck(d, p, n) > 0 {
				out = append(out, w)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (e *enchant) suggest(_ context.Context, word, language string) (out []string, err error) {
	err = e.with(word, language, func(d uintptr, p *byte, n int) error {
		var count uintptr
		list := enchantDictSuggest(d, p, n, &count)
		if list == 0 {
			return nil
		}
		defer enchantDictFreeStringList(d, list)
		for _, s := range unsafe.Slice(*(**uintptr)(unsafe.Pointer(&list)), count) {
			out = append(out, cString(s))
		}
		return nil
	})
	return out, err
}

func (e *enchant) learn(word, language string) error {
	return e.with(word, language, func(d uintptr, p *byte, n int) error {
		enchantDictAdd(d, p, n)
		return nil
	})
}
