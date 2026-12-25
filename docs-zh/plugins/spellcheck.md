# 拼写检查

spellcheck 插件使用系统自带的拼写检查器，采用用户在系统中设置的语言和词典。它不附带词典，也不发送任何数据。全部用 Go 实现，没有 JavaScript 包，也不需要调用 `mygo.Use`。

| 系统 | 检查器 |
| --- | --- |
| Windows 8 及更高版本 | `ISpellChecker`，支持 Windows 已安装拼写功能的语言 |
| macOS | `NSSpellChecker` |
| Linux | 已安装的 Enchant 2（`libenchant-2.so.2`）及其词典 |
| 手机、浏览器及其他平台 | 无：`New` 返回 `errors.ErrUnsupported` |

## 在块编辑器中使用

```go
import (
	"github.com/egoist/mygo/plugins/spellcheck"
	"github.com/egoist/mygo/ui/mdeditor"
)

options := mdeditor.Options{Preset: mdeditor.Notion}
if checker, err := spellcheck.New(); err == nil {
	options.Spelling = checker
}
mdeditor.Editor(doc, options)
```

一个检查器可供应用的所有窗口共用。没有检查器时，编辑器不标记任何内容，设置中也没有对应的开关。`Options.Spelling` 是接口，应用也可以提供自己的检查器。

## 检查文本

```go
found, err := checker.Check(ctx, "I recieve it", nil)
// [{2 9}]: the runes of each misspelled word
words, err := checker.Suggest(ctx, "recieve", nil)
// receive, …
```

- `Check(ctx, text, languages)` 返回拼错的单词。偏移量以 rune 计，在表情符号和组合字符之后同样准确。
- `Suggest(ctx, word, languages)` 返回建议的单词，最可能的在前。
- `Learn(word)` 将单词加入用户词典，其他应用也会使用该词典。`Ignore(word)` 只让当前检查器放过这个单词。
- `Languages()` 列出有词典的语言，`Close` 释放检查器。

`languages` 是 `en-US` 这样的语言标签，nil 表示用户自己的语言。指定多种语言时，单词只要在其中一种语言中正确就算正确。每种语言只检查用其文字书写的单词，因此俄语和英语同时使用时互不影响；没有任何语言对应其文字的单词不会被标记。

这些方法可以从任意 goroutine 调用，但会等待系统返回，因此不要在主线程上调用。在 macOS 上，应用必须正在运行。
