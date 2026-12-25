# Spelling

The spellcheck plugin checks the spelling of text with the system's checker, in
the languages and with the dictionary the user has there. It has no dictionary
of its own, sends nothing anywhere, and is all Go: no JavaScript package, and
nothing to `mygo.Use`.

| System | Checker |
| --- | --- |
| Windows 8 and later | `ISpellChecker`, with the languages whose spelling Windows has installed |
| macOS | `NSSpellChecker` |
| Linux | Enchant 2 (`libenchant-2.so.2`) with its dictionaries, where they are installed |
| Phones, browsers, others | none: `New` returns `errors.ErrUnsupported` |

## In the block editor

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

One checker does for all the windows of an app. Without one the editor marks
nothing, and its settings have no switch for it.
[The block editor's guide](../ui/markdown-editor-parity.md#spelling) tells what
it checks. `Options.Spelling` is an interface, so an app can give it a checker
of its own.

## Checking text

```go
found, err := checker.Check(ctx, "I recieve it", nil)
// [{2 9}]: the runes of each misspelled word
words, err := checker.Suggest(ctx, "recieve", nil)
// receive, …
```

- `Check(ctx, text, languages)` returns the misspelled words. Offsets count
  runes, also after emoji and combining marks.
- `Suggest(ctx, word, languages)` returns what a word may mean, the likeliest
  first.
- `Learn(word)` adds a word to the user's dictionary, which other apps use too.
  `Ignore(word)` has it pass for this checker alone.
- `Languages()` lists the languages there are dictionaries for, and `Close`
  lets go of the checker.

`languages` are tags such as `en-US`, nil for the user's own. With more than one
a word is right when any of them has it. A language checks only words in its
script, so Russian and English together leave each other's words alone, and a
word in a script none of them has is never misspelled.

The methods may be called from any goroutine, and wait for the system: call them
off the main thread. On macOS they need the app to be running.
