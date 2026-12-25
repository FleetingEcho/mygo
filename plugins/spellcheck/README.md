# spellcheck

The system's spelling checker for [MyGo](https://github.com/egoist/mygo) apps:
ISpellChecker on Windows, NSSpellChecker on macOS and Enchant on Linux, with
the user's own dictionaries.

```go
import "github.com/egoist/mygo/plugins/spellcheck"

checker, err := spellcheck.New()
if err == nil {
	options.Spelling = checker // of mdeditor.Options
}
```

See [the documentation](../../docs/plugins/spellcheck.md), and
`examples/block-editor`.
