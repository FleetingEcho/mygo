// Block Editor demonstrates source-preserving editing with MyGo's File
// menu, save prompts, recovery and external-change handling.
//
//	go run ./examples/block-editor [file.md …]
package main

import (
	"bytes"
	"embed"
	"errors"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/video"
)

// The window owns the mutable editor. File operations only see snapshots.
// Keep the encoding details out of the Markdown parser and the code editor.
type file struct {
	text ui.TextSnapshot
	// folder is where the files the text names are, and home what follows it
	// in the document's window.
	folder    string
	home      *home
	bom, crlf bool
	err       error
}

func readFile(r io.Reader) (file, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return file{}, err
	}
	if !utf8.Valid(data) {
		return file{}, errors.New("invalid UTF-8")
	}
	var f file
	if src, ok := r.(*os.File); ok {
		f.folder = filepath.Dir(src.Name())
		if inRecovery(src.Name()) {
			data, f.folder = cutFolder(data)
		}
	}
	data, f.bom = bytes.CutPrefix(data, []byte("\xef\xbb\xbf"))
	f.crlf = bytes.Contains(data, []byte("\r\n")) && bytes.Count(data, []byte("\r\n")) == bytes.Count(data, []byte("\n"))
	if f.crlf {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	f.text = ui.NewTextBuffer(string(data)).Snapshot()
	return f, nil
}

func writeFile(w io.Writer, f file) error {
	if f.err != nil {
		return f.err
	}
	note := ""
	if out, ok := w.(*os.File); ok && f.folder != "" {
		if inRecovery(out.Name()) {
			note = "\n<!--files:" + url.PathEscape(f.folder) + "-->"
		} else {
			var err error
			if f, err = takeAlong(f, filepath.Dir(out.Name())); err != nil {
				return err
			}
		}
	}
	if err := writeText(w, f); err != nil || note == "" {
		return err
	}
	_, err := io.WriteString(w, note)
	return err
}

func writeText(w io.Writer, f file) error {
	if f.bom {
		if _, err := io.WriteString(w, "\xef\xbb\xbf"); err != nil {
			return err
		}
	}
	if f.crlf {
		_, err := w.Write(bytes.ReplaceAll([]byte(f.text.String()), []byte("\n"), []byte("\r\n")))
		return err
	}
	_, err := f.text.WriteTo(w)
	return err
}

func equal(a, b file) bool {
	if a.err != nil || b.err != nil || a.bom != b.bom || a.crlf != b.crlf || a.text.ByteLen() != b.text.ByteLen() {
		return false
	}
	_, changed := a.text.EditFrom(b.text)
	return !changed
}

func chinese() bool { return strings.HasPrefix(mygo.App.Locale(), "zh") }

type messages struct {
	split, conflict string
}

func localMessages() messages {
	if strings.HasPrefix(ui.Current().Locale(), "zh") {
		return messages{"分屏编辑", "磁盘上的文件已更改。保存时可选择保留哪个版本。"}
	}
	return messages{"Split editor", "The file changed on disk. Save to choose which version to keep."}
}

// documents are the app's, which a link to a note opens another of.
var documents *mygo.Documents[file]

func editor(f file, publish func(file), fullScreen func(bool)) {
	raw := ui.NewTextBuffer("")
	raw.Restore(f.text)
	doc := mdeditor.NewDocument(raw.String())
	doc.SetSelection(0, 0)
	h := f.home
	if h == nil {
		h = newHome("", f.folder)
	}
	h.doc, h.view, h.report, h.moved = nil, mdeditor.View{}, nil, func(folder string) { f.folder = folder; publish(f) }
	binding, err := mdeditor.NewBindingWithSource(doc, raw)
	if err != nil {
		// Never replace source we could not align with a normalized export.
		ui.Text(err.Error())
		input := ui.TextAreaBufferBase(raw)
		input.Style(style.Grow(1), style.Font("monospace"))
		input.OnChange(func() { f.text = raw.Snapshot(); publish(f) })
		return
	}
	notice := ui.NewSignal("")
	ui.Show(func() bool { return notice.Get() != "" }, func() {
		ui.Text(notice.Get).Style(style.Padding(8), style.Background(style.Palette.Warning.Alpha(0.15)))
	})
	options := mdeditor.Options{
		RemoteMedia: true, FullScreen: fullScreen,
		Preset: mdeditor.Notion, Binding: binding, SourceMode: true, StatusBar: true,
		Spelling:    spelling,
		CompareText: textOrder(ui.Current().Locale()),
		OnError:     func(err error) { notice.Set(err.Error()) },
		OnChange: func() {
			f.text, f.err = binding.Snapshot()
			if f.err != nil {
				notice.Set(f.err.Error())
			} else {
				notice.Set("")
			}
			f.folder = h.at()
			publish(f)
		},
	}
	if strings.HasPrefix(ui.Current().Locale(), "zh") {
		options.Messages = &mdeditor.Messages{Settings: "设置", Done: "完成", Cancel: "取消", FocusMode: "专注模式", TypewriterMode: "打字机模式", GoToHeading: "跳转到标题", SearchHeadings: "搜索标题", NoMatchingHeadings: "没有匹配的标题", GoBack: "返回", CalloutNote: "注意", CalloutTip: "提示", CalloutImportant: "重要", CalloutWarning: "警告", CalloutCaution: "危险", GoForward: "前进", PreviewImage: "预览图片", PreviousImage: "上一张", NextImage: "下一张", ClosePreview: "关闭预览", ZoomIn: "放大", ZoomOut: "缩小", ResetZoom: "重置缩放", EditDiagram: "编辑", RenderDiagram: "渲染", PlayMedia: "播放", PauseMedia: "暂停", SeekMedia: "进度", PlaybackSpeed: "倍速", MuteMedia: "静音", UnmuteMedia: "取消静音", VolumeMedia: "音量", FullScreenMedia: "全屏", ExitFullScreen: "退出全屏", LoopMedia: "循环播放", PlayRemoteMedia: "播放来自 %s 的内容",
			LinkPreview: "链接预览", CopyLink: "复制链接", EditLink: "编辑链接", RemoveLink: "移除链接", NoSuchHeading: "没有对应的标题", CheckSpelling: "检查拼写", IgnoreWord: "忽略", LearnWord: "添加到词典", NoSuggestions: "没有建议",
			SortAscending: "升序排序", SortDescending: "降序排序",
			Add: "添加", AddImageDialog: "添加图片", AddImagesDialog: "添加 %d 张图片", AddFileDialog: "添加文件", AddFilesDialog: "添加 %d 个文件", AndMore: "还有 %d 个",
			CopyFiles: "复制", CopyFilesHint: "副本随文档保存，移动或发送文档时一起带走。", LinkFiles: "链接", LinkFilesHint: "文档只指向原文件，原文件不能移动或删除。",
			CopyDropped: "复制拖入的文件", CopyIntoFolder: "复制到文件夹", ImageFolder: "图片文件夹", FolderHint: "相对于文档所在的文件夹", FolderCreated: "文件夹不存在时会创建，文档中使用相对路径。", FolderNote: "对之后粘贴的图片和复制的文件生效，已添加的留在原处。",
			NameByContent: "按内容命名粘贴的图片", DontAskAgain: "不再询问", AddWithoutAsking: "添加时不再询问", AddingFiles: "正在添加文件…",
			ReadOnlyFiles: "文档是只读的，无法添加文件", FilesInSource: "请先返回编辑器再添加文件"}
	}
	addFiles(&options, doc, h)
	notes := addCommands(&options, doc, h.base(), func(path string) error {
		_, err := documents.Open(path)
		return err
	})
	h.doc, h.moved = doc, func(folder string) {
		f.folder, options.ImageBase = folder, folder
		notes.moveTo(folder)
		publish(f)
	}
	split := ui.NewSignal(false)
	width := ui.NewSignal(float32(42))
	ui.Switch(split, localMessages().split)
	ui.Show(split, func() {
		h.view = splitEditor(doc, options, width)
	}, func() { h.view = mdeditor.Editor(doc, options) })
	h.restorePlace()
}

// soundFile reports whether name is of sound alone.
func soundFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".m4a", ".wav", ".ogg", ".flac", ".aac", ".opus":
		return true
	}
	return false
}

// openMedia opens the videos and sounds in the document's folder, and those on
// the web (Options.RemoteMedia).
func openMedia(h *home) func(string) (*ui.VideoPlayer, error) {
	return func(src string) (*ui.VideoPlayer, error) {
		if u, err := url.Parse(src); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			if soundFile(u.Path) {
				return video.OpenAudioURL(src)
			}
			return video.OpenURL(src)
		}
		file, err := h.find(src)
		switch {
		case err != nil:
			return nil, nil
		case soundFile(file):
			return video.OpenAudio(file)
		}
		return video.Open(file)
	}
}

// Both views edit the same binding. A raw edit can change just the spelling,
// so publish it even when no change of rich text follows.
func splitEditor(doc *mdeditor.Document, options mdeditor.Options, width *ui.Signal[float32]) mdeditor.View {
	options.SourceMode = false
	b := options.Binding
	var raw mdeditor.RawView
	var visual mdeditor.View
	ui.SplitPercent(width, func() {
		raw = b.RawEditor()
		raw.Style(style.Grow(1), style.MinWidth(0))
		raw.OnChange(options.OnChange)
	}, func() {
		visual = mdeditor.Editor(doc, options)
	}).Limits(ui.SplitLimits{FirstMin: 120, SecondMin: 300}).Style(style.Grow(1), style.MinHeight(0))
	if _, err := b.Synchronize(raw, visual); err != nil {
		options.OnError(err)
	}
	return visual
}

func window(doc *mygo.Document[file]) *mygo.Window {
	openSpelling()
	reload := ui.NewSignal(0)
	state := ui.NewSignal(doc.State())
	h := newHome(doc.Path(), doc.Content().folder)
	content := func() file {
		f := doc.Content()
		f.home, f.folder = h, h.at()
		return f
	}
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{Width: 1000, Height: 720, StateKey: "block-editor", Content: ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Show(func() bool { return state.Get().Conflict }, func() {
				ui.Text(localMessages().conflict).Style(style.Padding(8), style.Background(style.Palette.Warning.Alpha(0.15)))
			})
			ui.DynamicOn(reload.Get, func(int) { editor(content(), doc.Set, func(on bool) { win.SetFullScreen(on) }) })
		})
	})})
	doc.OnReload(func() {
		win.Update(func() {
			if at, ok := h.view.Position(); ok {
				h.position = &at
			}
			reload.Set(reload.Peek() + 1)
		})
	})
	doc.OnStateChange(func(s mygo.DocumentState) {
		win.Update(func() {
			state.Set(s)
			if s.Path != "" {
				h.follow(s.Path, win.Update, func(rewritten bool, err error) { followed(doc, h, rewritten, err) })
			}
		})
	})
	keep := func() {
		if err := h.keepPlace(); err != nil {
			log.Print(err)
		}
	}
	win.OnBlur(keep)
	win.OnClose(func(*mygo.CloseEvent) { keep() })
	return win
}

// followed settles a document that moved with its files. Saving wrote the
// addresses that changed already, and the editor made the same changes.
func followed(doc *mygo.Document[file], h *home, rewritten bool, err error) {
	if err != nil && h.report != nil {
		h.report(err)
	}
	if !rewritten {
		return
	}
	f, err := os.Open(doc.Path())
	if err != nil {
		return
	}
	defer f.Close()
	if saved, err := readFile(f); err == nil && equal(saved, doc.Content()) {
		doc.SetEdited(false)
	}
}

//go:embed welcome.md
var welcome string

//go:embed welcome.zh.md
var welcomeZH string

// The welcome's video and sound, played from a folder of their own.
//
//go:embed media
var welcomeMedia embed.FS

func writeWelcomeMedia() (string, error) {
	dir := newDraftFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, os.CopyFS(dir, welcomeMedia)
}

// removeWelcomeMedia deletes the welcome's folder at quit, unless something was
// added to it or a recovery copy still names it.
func removeWelcomeMedia(dir string) {
	named, err := recoveryCopies()
	if err != nil || bytes.Contains(named, []byte(filepath.Base(dir))) {
		return
	}
	if added, err := os.ReadDir(dir); err == nil && len(added) == 1 {
		os.RemoveAll(dir)
	}
}

// An opened or recovered document also consumes the first window.
// File > New should always give the user a blank page after launch.
type launch struct {
	opened atomic.Bool
	media  string // the folder of the welcome's media
}

func (l *launch) untitled(locale string) file {
	if l.opened.Swap(true) {
		return file{}
	}
	text := welcome
	if strings.HasPrefix(locale, "zh") {
		text = welcomeZH
	}
	return file{text: ui.NewTextBuffer(text).Snapshot(), folder: l.media}
}

func main() {
	mygo.App.SetLanguages("en", "zh-Hans", "zh-Hant")
	go sweepDrafts(time.Now())
	var start launch
	if dir, err := writeWelcomeMedia(); err != nil {
		log.Print(err)
	} else {
		start.media = dir
		defer removeWelcomeMedia(dir)
	}
	documents = mygo.NewDocuments(mygo.DocumentsOptions[file]{
		Types: []mygo.DocumentType{{Name: "Markdown", Extensions: []string{"md", "markdown"}}},
		New:   func() file { return start.untitled(mygo.App.Locale()) },
		Read:  readFile, Write: writeFile, Equal: equal,
		Window: func(doc *mygo.Document[file]) *mygo.Window {
			start.opened.Store(true)
			return window(doc)
		},
		Autosave: mygo.AutosaveOff, AskOnQuit: true,
	})
	mygo.App.WhenReady(func() { setMenu(mygo.App.Locale()) })
	mygo.App.OnLocaleChanged(setMenu)
	if err := mygo.App.Run(); err != nil {
		log.Print(err)
	}
}
