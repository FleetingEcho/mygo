package mygo

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"github.com/egoist/mygo/internal/platform"
)

// PDFOptions configures Page.PrintToPDF and HTMLToPDF. The zero value
// prints Letter pages in portrait orientation with margins of 0.4 inch and
// without backgrounds, like a browser's print dialog.
type PDFOptions struct {
	// PageSize is the size of the paper; the zero value is PageLetter.
	PageSize  PageSize
	Landscape bool
	// Margins surround the content of every page; nil means 0.4 inch on
	// every side, &Margins{} none.
	Margins *Margins
	// Background prints background colors and images, which printing
	// leaves out by default.
	Background bool
}

// PageSize is the size of a sheet of paper in inches, in portrait
// orientation.
type PageSize struct{ Width, Height float64 }

// Paper sizes.
var (
	PageLetter  = PageSize{8.5, 11}
	PageLegal   = PageSize{8.5, 14}
	PageTabloid = PageSize{11, 17}
	PageA3      = PageSize{11.69, 16.54}
	PageA4      = PageSize{8.27, 11.69}
	PageA5      = PageSize{5.83, 8.27}
)

// Margins are page margins in inches.
type Margins struct{ Top, Right, Bottom, Left float64 }

func (opts PDFOptions) platform() platform.PDFOptions {
	size := opts.PageSize
	if size.Width <= 0 || size.Height <= 0 {
		size = PageLetter
	}
	m := Margins{0.4, 0.4, 0.4, 0.4}
	if opts.Margins != nil {
		m = *opts.Margins
	}
	return platform.PDFOptions{
		Landscape: opts.Landscape, PageWidth: size.Width, PageHeight: size.Height,
		MarginTop: m.Top, MarginRight: m.Right, MarginBottom: m.Bottom, MarginLeft: m.Left,
		Background: opts.Background,
	}
}

// PrintToPDF renders the page as a PDF document, laid out for printing
// (the page's print style sheets apply) on pages of the given size:
//
//	pdf, err := win.Page().PrintToPDF(mygo.PDFOptions{PageSize: mygo.PageA4, Background: true})
//
// The PDF's text copies and searches as the page's: on macOS, where the
// PDFs WebKit prints name radicals for many Chinese characters, as ⼈
// (U+2F08) for 人, PrintToPDF puts back the characters the fonts draw.
func (p *Page) PrintToPDF(opts PDFOptions) ([]byte, error) {
	if p.w.content {
		return nil, errNoPage
	}
	pdfOpts := opts.platform()
	if p.w.IsDestroyed() {
		return nil, errDestroyed
	}
	var pdf []byte
	r := nativeCall(func(done func(nativeResult)) {
		if p.w.IsDestroyed() {
			done(nativeResult{err: errDestroyed})
			return
		}
		ran := false
		p.w.do(func(n platform.Window) {
			ran = true
			n.PrintToPDF(pdfOpts, func(b []byte, err error) {
				pdf = b
				done(nativeResult{err: err})
			})
		})
		if !ran {
			done(nativeResult{err: errDestroyed})
		}
	})
	if r.err != nil {
		return nil, r.err
	}
	return fixPrintedPDF(pdf), nil
}

// printAddress is where the pages HTMLToPDF prints say they are: a name
// that no server has (RFC 6761).
const printAddress = "https://print.invalid/"

// HTMLToPDF prints a page of HTML as a PDF document, as Page.PrintToPDF
// prints a window's, without a window that shows:
//
//	pdf, err := mygo.HTMLToPDF(ctx, "<h1>Invoice</h1>", mygo.PDFOptions{PageSize: mygo.PageA4})
//
// It loads the page in a web view of its own, waits until the page's load
// event, with its pictures and style sheets, and prints it. Relative URLs
// lead nowhere, so give what the page needs in it, as data: URLs, or by its
// whole address. The page is untrusted (PageOptions.Untrusted), but its
// scripts run and it may load from the network: for HTML of others, forbid
// both with a Content-Security-Policy, as mdeditor.ExportHTML does.
//
// It returns ctx's error when ctx ends first, and an error of
// errors.ErrUnsupported on phones and in browsers, whose web views print no
// PDFs. The app's windows (Windows, App.OnWindowCreated,
// App.OnWindowAllClosed) don't count the web view. As NewWindow, it waits for
// the application to be ready, and panics on the main thread before.
func HTMLToPDF(ctx context.Context, html string, opts PDFOptions) ([]byte, error) {
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
	default:
		return nil, fmt.Errorf("mygo: printing HTML to PDF on %s: %w", runtime.GOOS, errors.ErrUnsupported)
	}
	if !isMainThread() {
		select {
		case <-App.readyCh:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	} else if !App.IsReady() {
		panic("mygo: HTMLToPDF called before the application is ready; call it in App.WhenReady")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var pdf []byte
	var w *Window
	stop := func() bool { return true }
	r := nativeCall(func(done func(nativeResult)) {
		fail := func(err error) { done(nativeResult{err: err}) }
		var err error
		if w, err = newPrintWindow(); err != nil {
			fail(err)
			return
		}
		printing := false
		w.pg.OnDidFinishLoad(func() {
			// Not the blank page's, which the web view may open with.
			if printing || w.native == nil || w.html == nil || !w.html.shown {
				return
			}
			printing = true
			w.native.PrintToPDF(opts.platform(), func(b []byte, err error) {
				if err == nil && len(b) == 0 {
					err = errors.New("mygo: printing to PDF gave an empty document")
				}
				pdf = b
				fail(err)
			})
		})
		w.pg.OnDidFailLoad(func(err *LoadError) { fail(err) })
		w.pg.OnRenderProcessGone(func(reason string) { fail(errors.New("mygo: the page to print is gone: " + reason)) })
		w.OnClosed(func() { fail(errDestroyed) }) // by the page's window.close()
		// WebView2 may find only now that it cannot make a web view, which
		// loading a page would not tell. The function returns a string, as
		// backends expect.
		w.native.CallAsyncFunction("return ''", func(_ string, err error) {
			switch {
			case err != nil:
				fail(err)
			case w.native != nil:
				w.loadHTML(w.native, html, printAddress)
			}
		})
		stop = context.AfterFunc(ctx, func() { postMain(func() { fail(ctx.Err()) }) })
	})
	stop()
	if w != nil {
		w.Destroy()
	}
	if r.err != nil {
		return nil, r.err
	}
	return fixPrintedPDF(pdf), nil
}

// newPrintWindow makes the hidden window of a page to print, which, as the
// page of a web view, no list holds: an app without windows, as one in the
// tray, would else quit as the print's closes. Main thread only.
func newPrintWindow() (*Window, error) {
	windows.Lock()
	windows.nextID++
	id := windows.nextID
	windows.Unlock()
	w := &Window{id: id, unlisted: true, untrusted: true, secret: randomText(), active: true}
	w.pg = &Page{w}
	w.resetPage()
	o := w.platformOptions(&WindowOptions{Width: 800, Height: 1000, Page: PageOptions{Untrusted: true}})
	o.Unlisted = true
	n, err := backend().NewWindow(o, &windowHandler{w})
	if err != nil {
		return nil, fmt.Errorf("mygo: cannot create the page to print: %w", err)
	}
	w.native = n
	return w, nil
}
