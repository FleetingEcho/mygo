package mdeditor

import (
	"fmt"
	"path"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// player returns the player of src, made once by Options.Media, or nil.
func (state *editorState) player(src string) *ui.VideoPlayer {
	if state.opts.Media == nil {
		return nil
	}
	s := &state.stands
	if p, ok := s.players[src]; ok {
		return p
	}
	p, err := state.opts.Media(src)
	if err != nil {
		state.report(err)
		p = nil
	}
	if p != nil {
		// A player plays as soon as it shows: opening a document starts
		// nothing.
		p.Pause()
	}
	if s.players == nil {
		s.players = map[string]*ui.VideoPlayer{}
	}
	s.players[src] = p
	return p
}

// closePlayers stops what plays, as the editor goes.
func (state *editorState) closePlayers() {
	for _, p := range state.stands.players {
		if p != nil {
			p.Close()
		}
	}
	state.stands.players = nil
}

const (
	videoWidth    = 640
	controlHeight = 32
)

// mediaStand shows a video with its controls under it, or the controls of a
// sound.
func (state *editorState) mediaStand(player *ui.VideoPlayer, src string, video bool) richtext.Stand {
	return richtext.Stand{Keep: true, Element: func(width float32) ui.Element {
		w := min(width, videoWidth)
		box := ui.Column().Style(style.Width(w), style.Gap(6), style.Padding(4, 0))
		box.Children(func() {
			if video {
				ui.Video(player).Fit(ui.Contain).Label(path.Base(src)).
					Style(style.Width(w), style.Height(w*9/16), style.Radius(8), style.Background(style.RGB(0, 0, 0)))
			}
			if !video {
				// A player moves while an element shows it, a sound's too.
				ui.Video(player).Style(style.Position(style.Absolute), style.Width(1), style.Height(1), style.Opacity(0))
			}
			mediaControls(state, player, src, video)
		})
		return box
	}}
}

func mediaControls(state *editorState, player *ui.VideoPlayer, src string, video bool) {
	msg := state.m()
	seek := ui.NewSignal(0.0)
	ui.Row().Style(style.Height(controlHeight), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Button(func() string {
			if player.IsPlaying() {
				return msg.PauseMedia
			}
			return msg.PlayMedia
		}).OnClick(func() {
			if player.Playing() {
				player.Pause()
			} else {
				player.Play()
			}
		})
		ui.Effect(func() { seek.Set(player.Position().Seconds()) })
		ui.Effect(func() {
			v := seek.Get()
			if ui.Untrack(func() bool { d := v - player.Position().Seconds(); return d > 0.3 || d < -0.3 }) {
				player.Seek(time.Duration(v * float64(time.Second)))
			}
		})
		ui.Dynamic(func() {
			ui.Slider(seek, 0, max(player.Duration().Seconds(), 0.001)).Label(msg.SeekMedia).Style(style.Grow(1))
		})
		ui.Text(func() string {
			if player.Err() != nil {
				return path.Base(src) + " ⚠"
			}
			clock := func(d time.Duration) string { return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60) }
			return clock(player.Position()) + " / " + clock(player.Duration())
		}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	})
	if video {
		return
	}
	ui.Text(path.Base(src)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
}
