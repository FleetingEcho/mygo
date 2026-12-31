//go:build !js

package mygo

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

type printResult struct {
	pdf []byte
	err error
}

// startPrint calls HTMLToPDF, and returns the fake window it prints once
// that asks whether its web view works, with what answers it.
func startPrint(ctx context.Context, t *testing.T, opts PDFOptions) (*fake.Window, func(error), chan printResult) {
	t.Helper()
	type asked struct {
		w      *fake.Window
		answer func(string, error)
	}
	ask := make(chan asked, 1)
	onMain(func() {
		fb.OnNewWindow = func(w *fake.Window) {
			w.AsyncCallback = func(_ string, cb func(string, error)) { ask <- asked{w, cb} }
		}
	})
	done := make(chan printResult, 1)
	go func() {
		pdf, err := HTMLToPDF(ctx, "<p>printed</p>", opts)
		done <- printResult{pdf, err}
	}()
	a := wait.For(t, "the page to print", ask)
	onMain(func() { fb.OnNewWindow = nil })
	return a.w, func(err error) { onMain(func() { a.answer("0", err) }) }, done
}

func TestHTMLToPDF(t *testing.T) {
	created, closed := 0, 0
	defer App.OnWindowCreated(func(*Window) { created++ })()
	defer App.OnWindowAllClosed(func() { closed++ })()
	before := len(Windows())

	fw, answer, done := startPrint(t.Context(), t, PDFOptions{PageSize: PageA4, Background: true})
	answer(nil)
	if html := onMainValue(func() []string { return slices.Clone(fw.HTML) }); !slices.Equal(html, []string{"<p>printed</p>"}) {
		t.Fatalf("loaded %q", html)
	}
	if n := len(Windows()); n != before {
		t.Errorf("%d windows while printing, want %d", n, before)
	}
	// The end of the blank page's load prints nothing.
	onMain(func() { fw.H.LoadFinished() })
	if got := onMainValue(func() platform.PDFOptions { return fw.PDF }); got != (platform.PDFOptions{}) {
		t.Errorf("printed the blank page: %+v", got)
	}
	onMain(func() {
		fw.H.NavigationCommitted(printAddress)
		fw.H.LoadFinished()
	})
	r := wait.For(t, "the PDF", done)
	if r.err != nil || string(r.pdf) != "%PDF-1.4 fake" {
		t.Fatalf("HTMLToPDF = %q, %v", r.pdf, r.err)
	}
	want := platform.PDFOptions{PageWidth: 8.27, PageHeight: 11.69, MarginTop: 0.4, MarginRight: 0.4, MarginBottom: 0.4, MarginLeft: 0.4, Background: true}
	if got := onMainValue(func() platform.PDFOptions { return fw.PDF }); got != want {
		t.Errorf("options = %+v, want %+v", got, want)
	}
	if !fw.IsClosed() {
		t.Error("the page's window is left")
	}
	// An app without windows would quit as its last one closes.
	onMain(func() {
		if created != 0 || closed != 0 {
			t.Errorf("the app heard of the page's window: %d created, %d times all closed", created, closed)
		}
	})
}

func TestHTMLToPDFFails(t *testing.T) {
	broken := errors.New("no web view")
	for _, tt := range []struct {
		name string
		fail func(fw *fake.Window, answer func(error), cancel func())
		want error // nil for any
	}{
		{"no web view", func(_ *fake.Window, answer func(error), _ func()) { answer(broken) }, broken},
		{"load", func(fw *fake.Window, answer func(error), _ func()) {
			answer(nil)
			onMain(func() { fw.H.LoadFailed(printAddress, 1, "failed") })
		}, nil},
		{"crash", func(fw *fake.Window, answer func(error), _ func()) {
			answer(nil)
			onMain(func() { fw.H.RenderProcessGone("crashed") })
		}, nil},
		{"closed by the page", func(fw *fake.Window, answer func(error), _ func()) {
			answer(nil)
			onMain(func() { fw.H.ClosedByPage() })
		}, errDestroyed},
		{"canceled", func(_ *fake.Window, _ func(error), cancel func()) { cancel() }, context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			fw, answer, done := startPrint(ctx, t, PDFOptions{})
			tt.fail(fw, answer, cancel)
			r := wait.For(t, "HTMLToPDF to fail", done)
			if r.err == nil || r.pdf != nil || tt.want != nil && !errors.Is(r.err, tt.want) {
				t.Errorf("HTMLToPDF = %q, %v; want the error %v", r.pdf, r.err, tt.want)
			}
			if !fw.IsClosed() {
				t.Error("the page's window is left")
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := HTMLToPDF(ctx, "", PDFOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled before: %v", err)
	}
}
