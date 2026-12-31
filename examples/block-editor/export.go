package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
)

type exportMessages struct {
	export, html, pdf, failed, unsupported string
}

func exportMessagesIn(locale string) exportMessages {
	if strings.HasPrefix(locale, "zh") {
		return exportMessages{"导出", "HTML…", "PDF…", "无法导出文稿", "此平台不支持导出 PDF。可以导出 HTML，再用浏览器打印。"}
	}
	return exportMessages{"Export", "HTML…", "PDF…", "The document could not be exported", "Exporting PDF is not supported on this platform. Export HTML and print it in a browser instead."}
}

// setMenu puts Export into the standard File menu.
func setMenu(locale string) {
	menu := []*mygo.MenuItem{{Role: mygo.RoleFileMenu, Submenu: fileMenu(locale)}, {Role: mygo.RoleEditMenu}}
	if runtime.GOOS == "darwin" {
		menu = append([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}}, menu...)
		menu = append(menu, &mygo.MenuItem{Role: mygo.RoleViewMenu}, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	}
	mygo.App.SetMenu(mygo.NewMenu(menu))
}

func fileMenu(locale string) []*mygo.MenuItem {
	var items []*mygo.MenuItem
	for _, it := range mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleFileMenu}}).Items()[0].Submenu {
		items = append(items, &mygo.MenuItem{Role: it.Role, Type: it.Type})
	}
	m := exportMessagesIn(locale)
	export := &mygo.MenuItem{Label: m.export, Submenu: []*mygo.MenuItem{
		{Label: m.html, Click: func(_ *mygo.MenuItem, win *mygo.Window) { startExport(win, "html") }},
		{Label: m.pdf, Click: func(_ *mygo.MenuItem, win *mygo.Window) { startExport(win, "pdf") }},
	}}
	// After the items that write the document.
	at := len(items)
	if i := slices.IndexFunc(items, func(it *mygo.MenuItem) bool { return it.Role == mygo.RoleRevert }); i >= 0 {
		at = i + 1
	}
	return slices.Insert(items, at, mygo.Separator(), export)
}

// startExport exports the document win shows, off the UI thread.
func startExport(win *mygo.Window, format string) {
	if win == nil {
		return
	}
	doc := documents.ForWindow(win)
	if doc == nil {
		return
	}
	content, name, path := doc.Content(), doc.Name(), doc.Path()
	if path != "" {
		content.folder = filepath.Dir(path)
	}
	locale := mygo.App.Locale()
	size := paperSize(mygo.App.Region().Locale)
	// Closing the document gives its export up.
	ctx, cancel := context.WithCancel(context.Background())
	off := win.OnClosed(cancel)
	go func() {
		defer cancel()
		defer off()
		err := export(ctx, win, content, name, path, format, size)
		if err == nil || ctx.Err() != nil {
			return
		}
		m := exportMessagesIn(locale)
		detail := err.Error()
		if errors.Is(err, errors.ErrUnsupported) {
			detail = m.unsupported
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageError, Message: m.failed, Detail: detail})
	}()
}

func export(ctx context.Context, win *mygo.Window, content file, name, path, format string, size mygo.PageSize) error {
	if content.err != nil {
		return content.err
	}
	if format == "pdf" && !printsPDF() {
		return errNoPDF
	}
	name = strings.TrimSuffix(name, filepath.Ext(name))
	target := name + "." + format
	if path != "" {
		target = filepath.Join(filepath.Dir(path), target)
	}
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, DefaultPath: target, CreateDirectories: true,
		Filters: []mygo.FileFilter{{Name: strings.ToUpper(format), Extensions: []string{format}}}})
	if err != nil || target == "" {
		return err
	}
	data := []byte(exportPage(content, name, format == "pdf"))
	if format == "pdf" {
		if data, err = mygo.HTMLToPDF(ctx, string(data), pdfOptions(size)); err != nil {
			return err
		}
	}
	return mygo.WriteFileSafely(target, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// exportPage returns the document as a page that holds its pictures, so that
// it can go anywhere.
func exportPage(content file, name string, print bool) string {
	o := mdeditor.ExportOptions{Name: name, Print: print}
	if content.folder != "" {
		if root, err := os.OpenRoot(content.folder); err == nil {
			defer root.Close()
			left := int64(64 << 20) // of all pictures
			o.Image = func(name string) ([]byte, bool) {
				data, ok := readPicture(root, name, min(left, 24<<20))
				if !ok && filepath.Base(name) == name {
					// ![[name]] may be anywhere in the folder, as in the editor.
					if at := findByName(content.folder, name); at != "" {
						data, ok = readPicture(root, at, min(left, 24<<20))
					}
				}
				left -= int64(len(data))
				return data, ok
			}
		}
	}
	return mdeditor.NewDocument(content.text.String()).ExportHTML(o)
}

// readPicture reads a file within root of at most limit bytes. The root
// refuses names and links that leave it.
func readPicture(root *os.Root, name string, limit int64) ([]byte, bool) {
	name = filepath.FromSlash(name)
	if !filepath.IsLocal(name) {
		return nil, false
	}
	// A pipe would never open.
	if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	return data, err == nil && int64(len(data)) <= limit
}

var errNoPDF = fmt.Errorf("no page prints to PDF on %s: %w", runtime.GOOS, errors.ErrUnsupported)

// printsPDF reports whether the platform's web view prints to PDF: those of
// desktops do.
func printsPDF() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"
}

func pdfOptions(size mygo.PageSize) mygo.PDFOptions {
	return mygo.PDFOptions{PageSize: size, Background: true, Margins: &mygo.Margins{Top: 0.75, Right: 0.75, Bottom: 0.75, Left: 0.75}}
}

// paperSize returns the paper of the region of the user's formats: Letter in
// most of the Americas, as Unicode's CLDR has it, and A4 elsewhere.
func paperSize(locale string) mygo.PageSize {
	region, confidence := language.Make(locale).Region()
	if confidence == language.Exact && slices.Contains([]string{"BZ", "CA", "CL", "CO", "CR", "GT", "MX", "NI", "PA", "PH", "PR", "SV", "US", "VE"}, region.String()) {
		return mygo.PageLetter
	}
	return mygo.PageA4
}

// textOrder orders texts as the reader's language does, Chinese by pinyin.
func textOrder(locale string) func(a, b string) int {
	return collate.New(language.Make(locale), collate.IgnoreCase).CompareString
}
