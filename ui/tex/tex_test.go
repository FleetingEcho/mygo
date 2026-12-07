package tex

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var good = []string{
	``, `x`, `E = mc^2`, `a_{i}^{2}`, `\frac{1}{2}`, `\dfrac{a+b}{c-d}`, `\sqrt{x}`, `\sqrt[3]{x+1}`,
	`\sum_{i=0}^{n} i^2`, `\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}`, `\lim_{x \to 0} \frac{\sin x}{x} = 1`,
	`\alpha + \beta \leq \Gamma`, `\left( \frac{a}{b} \right)^2`, `\left\{ x \right.`, `\left| x \right|`,
	`\begin{pmatrix} a & b \\ c & d \end{pmatrix}`, `f(x) = \begin{cases} 1 & x > 0 \\ 0 & \text{otherwise} \end{cases}`,
	`\begin{aligned} a &= b \\ c &= d \end{aligned}`, `\mathbb{R}^n \times \mathcal{L}`, `\hat{x} + \bar{y} + \vec{v}`,
	`\binom{n}{k}`, `f'(x) + f''(x)`, `\overline{AB}`, `\text{if } x \neq y`, `\operatorname{argmax}_x f`, `x^{y^{z}}`,
	`{}_{2}F`, `中文 + 1.5`,
}

var bad = []string{
	`\frac{1}`, `{x`, `x}`, `x^`, `x^1^2`, `\left( x`, `x \right)`, `\nosuchcommand`, `\begin{matrix} a`,
	`\begin{nothing} a \end{nothing}`, `\begin{matrix} a \end{pmatrix}`, `\`,
	strings.Repeat("{", 200) + strings.Repeat("}", 200),
}

func TestCompile(t *testing.T) {
	for _, src := range good {
		for _, display := range []bool{false, true} {
			l := Compile(src, 16, display)
			if l.Err != nil {
				t.Errorf("%q: %v", src, l.Err)
				continue
			}
			if src != "" && src != `{}` && (l.Width <= 0 || l.Ascent+l.Descent <= 0) {
				t.Errorf("%q: size %v %v %v", src, l.Width, l.Ascent, l.Descent)
			}
		}
	}
	for _, src := range bad {
		l := Compile(src, 16, false)
		if l.Err == nil {
			t.Errorf("%.40q parsed", src)
		}
		if l.Width <= 0 {
			t.Errorf("%.40q: a source that does not parse shows as text", src)
		}
	}
}

func TestShapes(t *testing.T) {
	plain := Compile(`a`, 20, false)
	frac := Compile(`\frac{a}{b}`, 20, true)
	if frac.Ascent+frac.Descent <= 1.5*(plain.Ascent+plain.Descent) {
		t.Errorf("a fraction is not taller than a letter: %v %v", frac, plain)
	}
	shown, within := Compile(`\sum_{i}^{n} x`, 20, true), Compile(`\sum_{i}^{n} x`, 20, false)
	if shown.Ascent+shown.Descent <= within.Ascent+within.Descent || shown.Width >= within.Width+20 {
		t.Errorf("limits do not stack in display style: %+v %+v", shown, within)
	}
	matrix := Compile(`\begin{pmatrix}1\\2\\3\end{pmatrix}`, 20, true)
	if matrix.Ascent+matrix.Descent < 60 {
		t.Errorf("three rows are %v tall", matrix.Ascent+matrix.Descent)
	}
	if Compile(`a`, 20, false) != plain {
		t.Error("layouts are not cached")
	}
}

// Every source draws, and any prefix of one, as a formula being typed is.
func TestDrawsAnyPrefix(t *testing.T) {
	var layouts []*Layout
	for _, src := range good {
		r := []rune(src)
		for i := 0; i <= len(r); i++ {
			layouts = append(layouts, Compile(string(r[:i]), 15, i%2 == 0))
		}
	}
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(600), style.Height(400)).Draw(func(p *ui.Painter, r ui.Rect) {
			for _, l := range layouts {
				l.Draw(p, r.X+10, r.Y+100, style.RGB(0, 0, 0))
			}
		})
	}, 600, 400)
	tt.Frame()
}

func FuzzCompile(f *testing.F) {
	for _, s := range append(append([]string{}, good...), bad...) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 400 {
			return
		}
		Compile(src, 14, true)
	})
}
