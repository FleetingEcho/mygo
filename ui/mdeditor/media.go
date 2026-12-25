package mdeditor

import (
	"fmt"
	"net/url"
	"path"
	"strings"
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

// dropPlayers closes the players of what the document no longer shows, as one
// whose source was changed, which would otherwise play on unseen.
func (state *editorState) dropPlayers() {
	s := &state.stands
	if len(s.players) == 0 {
		return
	}
	used := map[string]bool{}
	for _, g := range s.groups {
		if g.kind == standMedia {
			used[g.source] = true
		}
	}
	for src, p := range s.players {
		if !used[src] {
			if p != nil {
				p.Close()
				delete(s.settings, p)
			}
			delete(s.players, src)
		}
	}
}

// showsPlayer reports whether a player stands for the paragraph at position
// at, which then is no picture to frame, resize or align.
func (state *editorState) showsPlayer(at int) bool {
	s := state.indexStands()
	g := s.group(s.at(at))
	return g != nil && g.kind == standMedia && s.players[g.source] != nil
}

// closePlayers stops what plays, as the editor goes.
func (state *editorState) closePlayers() {
	for _, p := range state.stands.players {
		if p != nil {
			p.Close()
		}
	}
	state.stands.players, state.stands.settings = nil, nil
}

const (
	controlHeight = 32
)

// remoteMedia reports whether playing src connects to a server.
func remoteMedia(src string) bool {
	low := strings.ToLower(src)
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

// remoteDelay is how long a remote video or sound is in view before it is
// asked for: scrolling past it connects to nothing.
const remoteDelay = 250 * time.Millisecond

// remoteStand stands for a video or a sound not asked for yet: a card naming
// where it is, which fetches and plays it when pressed. Unless the app has the
// reader asked, it is fetched soon after it shows.
func (state *editorState) remoteStand(src string, video bool) richtext.Stand {
	return richtext.Stand{Key: "remote " + src, Element: func(float32) ui.Element {
		host := src
		if u, err := url.Parse(src); err == nil && u.Host != "" {
			host = u.Host
		}
		label := fmt.Sprintf(state.m().PlayRemoteMedia, host)
		if !state.opts.AskRemoteMedia {
			ui.OnCleanup(state.c.After(remoteDelay, func() { state.loadRemote(src) }))
		}
		box := ui.Column().Style(style.Width(style.Fill), style.Padding(4, 0))
		box.Children(func() {
			card := ui.ButtonBase().KeepFocus().Label(label).Tooltip(src).
				Style(style.Width(style.Fill), style.Gap(8), style.Radius(8), style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
					style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.SurfaceHover))).
				OnClick(func() { state.playRemote(src) })
			if video {
				card.Style(style.AspectRatio(16.0/9), style.NoShrink(true), style.Direction(style.Vertical))
			} else {
				card.Style(style.Height(56), style.Direction(style.Horizontal))
			}
			card.Children(func() {
				ui.Icon(toolbarIcons().play).Style(style.Width(28), style.Height(28))
				ui.Text(label).Style(style.FontSize(13), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
			})
		})
		return box
	}}
}

// playRemote is the reader asking for a remote video or sound.
func (state *editorState) playRemote(src string) {
	if player := state.loadRemote(src); player != nil {
		state.play(player)
	}
}

// loadRemote has the player of a remote video or sound stand for it, paused.
func (state *editorState) loadRemote(src string) *ui.VideoPlayer {
	s := &state.stands
	if s.allowed == nil {
		s.allowed = map[string]bool{}
	}
	s.allowed[src] = true
	player := state.player(src)
	state.respan()
	state.invalidate()
	return player
}

// videoShape is the width of a video's picture over its height, 16 by 9 until
// it is known. A tall one gets a square, not a column as long as the window.
func videoShape(player *ui.VideoPlayer) float32 {
	w, h := player.Size()
	if w <= 0 || h <= 0 {
		return 16.0 / 9
	}
	return max(1, float32(w)/float32(h))
}

// mediaStand shows a video with its controls over it, or the controls of a
// sound.
func (state *editorState) mediaStand(player *ui.VideoPlayer, src string, video bool) richtext.Stand {
	return richtext.Stand{Keep: true, Element: func(float32) ui.Element {
		// Over a player the pointer is no text's.
		box := ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(4, 0), style.Cursor(style.CursorDefault))
		box.Children(func() {
			if video {
				// As wide as the text, and as tall as its picture makes it, so that
				// no black bars frame it.
				screen := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(func() float32 { return videoShape(player) }),
					style.NoShrink(true), style.Radius(8), style.Overflow(style.Clip),
					style.Background(style.RGB(0, 0, 0)))
				screen.Children(func() { state.videoScreen(player, src, screen, false) })
				return
			}
			// A player moves while an element shows it, a sound's too.
			ui.Video(player).Style(style.Position(style.Absolute), style.Width(1), style.Height(1), style.Opacity(0))
			ui.Column().Style(style.Padding(8, 10, 6), style.Radius(10), style.Background(style.Palette.Surface),
				style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
				Children(func() { state.mediaControls(player, false, false, style.Palette.Text) })
			box.Focusable().FocusRing(false)
			state.playerKeys(box, player, false)
			ui.Text(path.Base(src)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		})
		return box
	}}
}

// videoScreen fills screen with a video and the controls over its foot. They
// go a while after the pointer and the keys were last used, and at once as the
// pointer leaves a video that plays. A click on the picture plays or pauses it.
func (state *editorState) videoScreen(player *ui.VideoPlayer, src string, screen ui.Element, full bool) {
	over, onBar, idle := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
		}
	}
	wake := func() {
		idle.Set(false)
		stop()
		cancel = state.c.After(controlsIdle, func() { idle.Set(true) })
	}
	wake()
	ui.OnCleanup(stop)
	screen.OnHover(func(in bool) {
		over.Set(in)
		if in {
			wake()
		}
	})
	screen.OnPointerMove(func(_, _ float32) { wake() })
	// A press on the picture gives it the keyboard, for the arrows.
	screen.Focusable().FocusRing(false)
	if full {
		screen.AutoFocus()
	}
	fast := state.playerKeys(screen, player, true)
	// Heard before the player's keys, which take what they know.
	screen.OnKey(func(ui.KeyEvent) bool { wake(); return false })
	ui.Video(player).Fit(ui.Contain).Label(path.Base(src)).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Cursor(style.CursorPointer)).
		OnClick(func() { state.togglePlaying(player) }).
		// A double click fills the window; its two clicks leave the video
		// playing as it was.
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				state.showFull(player, !full)
			}
		})
	white := style.RGB(255, 255, 255)
	bar := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(28, 12, 6), style.TextColor(white),
		style.Opacity(func() float32 {
			// The pointer resting on the controls keeps them.
			if onBar.Get() || !idle.Get() && (over.Get() || !player.IsPlaying()) {
				return 1
			}
			return 0
		}))
	// Dark at the foot, to read over any picture, and gone at the top.
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0), At: 0}, {Color: style.RGBA(0, 0, 0, 0.85), At: 1},
		}}, 0)
	})
	bar.OnHover(onBar.Set)
	bar.Children(func() { state.mediaControls(player, true, full, white) })
	ui.Show(fast.Get, func() {
		ui.Text(fmt.Sprintf("%g× ▶▶", float64(holdRate))).Style(style.Position(style.Absolute), style.Top(8), style.Right(8),
			style.Padding(4, 10), style.Radius(6), style.FontSize(12),
			style.Background(style.RGB(0, 0, 0).Alpha(0.6)), style.TextColor(style.RGB(255, 255, 255)))
	})
}

// seekStep is how far an arrow goes, longStep how far J and L do, holdRate
// how fast a video plays while the right arrow is held, and controlsIdle how
// long a video keeps its controls with nothing done to it.
const (
	seekStep     = 5 * time.Second
	longStep     = 10 * time.Second
	holdRate     = 3
	volumeStep   = 10
	controlsIdle = 3 * time.Second
	// unknownLength stands in seconds for one not yet learned.
	unknownLength = 0.001
)

// playerKeys gives a player its keys while el or what is in it has the
// keyboard, as video players have them: Space or K plays and pauses; the
// arrows go a step back or on, the left one held stepping on back and the
// right one held playing fast until let go; J and L go a longer step; up and
// down change the volume and M mutes; < and > change the speed; 0 to 9 go to
// that tenth, Home and End to the ends; F fills the window. The signal says
// it is playing fast.
func (state *editorState) playerKeys(el ui.Element, player *ui.VideoPlayer, video bool) *ui.Signal[bool] {
	fast := ui.NewSignal(false)
	// What the player did before the key was held.
	var rate float64
	playing, down := false, false
	seekTo := func(to time.Duration) {
		if d := player.Duration(); d > 0 {
			to = min(to, d)
		}
		player.Seek(max(0, to))
	}
	seek := func(by time.Duration) { seekTo(player.Position() + by) }
	step := func(by int) {
		i := 0
		for i < len(playbackRates)-1 && playbackRates[i] < player.Rate() {
			i++
		}
		state.setRate(player, playbackRates[min(len(playbackRates)-1, max(0, i+by))])
	}
	release := func() {
		if fast.Peek() {
			fast.Set(false)
			player.SetRate(rate)
			if !playing {
				player.Pause()
			}
		}
		down = false
	}
	el.OnKey(func(ev ui.KeyEvent) bool {
		// < and > are shifted keys.
		if (ev.Key == ui.KeyComma || ev.Key == ui.KeyPeriod) && ev.Mods&^ui.Shift == 0 {
			step(map[ui.Key]int{ui.KeyComma: -1, ui.KeyPeriod: 1}[ev.Key])
			return true
		}
		if ev.Mods != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeySpace, ui.KeyK:
			if !ev.Repeat {
				state.togglePlaying(player)
			}
		case ui.KeyLeft:
			seek(-seekStep)
		case ui.KeyRight:
			if !ev.Repeat {
				down = true
			} else if down && !fast.Peek() {
				rate, playing = player.Rate(), player.Playing()
				player.SetRate(holdRate)
				state.play(player)
				fast.Set(true)
			}
		case ui.KeyJ:
			seek(-longStep)
		case ui.KeyL:
			seek(longStep)
		case ui.KeyUp, ui.KeyDown:
			by := float64(volumeStep)
			if ev.Key == ui.KeyDown {
				by = -by
			}
			level := state.settingsOf(player).volume.Peek()
			if player.Muted() {
				level = 0
			}
			state.setVolume(player, level+by)
		case ui.KeyM:
			state.toggleMute(player)
		case ui.KeyHome:
			seekTo(0)
		case ui.KeyEnd:
			seekTo(player.Duration())
		case ui.KeyF:
			if !video {
				return false
			}
			if !ev.Repeat {
				state.showFull(player, !state.fullOpen.Peek())
			}
		default:
			if ev.Key < ui.Key0 || ev.Key > ui.Key9 {
				return false
			}
			seekTo(player.Duration() * time.Duration(ev.Key-ui.Key0) / 10)
		}
		return true
	})
	el.OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeyRight || !down {
			return false
		}
		if !fast.Peek() {
			seek(seekStep)
		}
		release()
		return true
	})
	// The keyboard going elsewhere lets go of the key.
	el.OnFocusLeave(release)
	ui.OnCleanup(release)
	return fast
}

// play plays one player, pausing the others: two would talk over each other.
func (state *editorState) play(player *ui.VideoPlayer) {
	for _, p := range state.stands.players {
		if p != nil && p != player {
			p.Pause()
		}
	}
	player.Play()
}

func (state *editorState) togglePlaying(player *ui.VideoPlayer) {
	if player.Playing() {
		player.Pause()
	} else {
		state.play(player)
	}
}

// playbackRates are the speeds the controls offer.
var playbackRates = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

// mediaSettings are what of a player its controls show and it does not tell
// of, shared by those in the text and those over the window.
type mediaSettings struct {
	rate        *ui.Signal[float64]
	muted, loop *ui.Signal[bool]
	// volume is in percent.
	volume *ui.Signal[float64]
}

func (state *editorState) settingsOf(player *ui.VideoPlayer) mediaSettings {
	s := &state.stands
	m, ok := s.settings[player]
	if !ok {
		m = mediaSettings{
			rate:   ui.NewSignal(player.Rate()).OwnedWrite(),
			muted:  ui.NewSignal(player.Muted()).OwnedWrite(),
			loop:   ui.NewSignal(player.Loop()).OwnedWrite(),
			volume: ui.NewSignal(player.Volume() * 100).OwnedWrite(),
		}
		if s.settings == nil {
			s.settings = map[*ui.VideoPlayer]mediaSettings{}
		}
		s.settings[player] = m
	}
	return m
}

func (state *editorState) setRate(player *ui.VideoPlayer, r float64) {
	player.SetRate(r)
	state.settingsOf(player).rate.Set(r)
}

// setVolume sets a volume from 0 to 100 percent, and is heard.
func (state *editorState) setVolume(player *ui.VideoPlayer, v float64) {
	v = min(100, max(0, v))
	player.SetVolume(v / 100)
	player.SetMuted(false)
	s := state.settingsOf(player)
	s.volume.Set(v)
	s.muted.Set(false)
}

func (state *editorState) toggleMute(player *ui.VideoPlayer) {
	// Unmuting what was turned all the way down turns it up.
	if player.Volume() == 0 {
		state.setVolume(player, 100)
		return
	}
	muted := !player.Muted()
	player.SetMuted(muted)
	state.settingsOf(player).muted.Set(muted)
}

func (state *editorState) toggleLoop(player *ui.VideoPlayer) {
	player.SetLoop(!player.Loop())
	state.settingsOf(player).loop.Set(player.Loop())
}

// mediaControls are a player's controls, drawn in ink: the bar of its place
// over a row of buttons. A video's also fill the window, and in full screen
// leave it.
func (state *editorState) mediaControls(player *ui.VideoPlayer, video, full bool, ink style.Color) {
	msg := state.m()
	settings := state.settingsOf(player)
	seek := ui.NewSignal(0.0)
	button := func(b ui.Element) ui.Element {
		hover := ink.Alpha(0.16)
		return b.Style(style.Cursor(style.CursorPointer), style.Height(28), style.Radius(6), style.TextColor(ink),
			style.Hover(style.Background(hover)))
	}
	ui.Effect(func() { seek.Set(player.Position().Seconds()) })
	ui.Effect(func() {
		v := seek.Get()
		if ui.Untrack(func() bool { d := v - player.Position().Seconds(); return d > 0.3 || d < -0.3 }) {
			player.Seek(time.Duration(v * float64(time.Second)))
		}
	})
	length := func() float64 { return max(player.Duration().Seconds(), unknownLength) }
	sl := state.mediaSlider(seek, length, ink, style.Palette.Accent, player, video).Label(msg.SeekMedia).
		Style(style.Height(14))
	// The length is learned after the bar is made.
	ui.Effect(func() { player.IsPlaying(); sl.Repaint() })
	ui.Row().Style(style.Height(controlHeight), style.Gap(2), style.Align(style.Center)).Children(func() {
		ui.Dynamic(func() {
			icon, label := toolbarIcons().play, msg.PlayMedia
			if player.IsPlaying() {
				icon, label = toolbarIcons().pause, msg.PauseMedia
			}
			button(iconButton(icon, label)).OnClick(func() { state.togglePlaying(player) })
		})
		ui.Dynamic(func() {
			icon, label := toolbarIcons().volume, msg.MuteMedia
			if settings.muted.Get() || settings.volume.Get() == 0 {
				icon, label = toolbarIcons().muted, msg.UnmuteMedia
			}
			button(iconButton(icon, label)).OnClick(func() { state.toggleMute(player) })
		})
		// The volume in percent, at zero while muted.
		level := ui.NewSignal(0.0)
		ui.Effect(func() {
			v := settings.volume.Get()
			if settings.muted.Get() {
				v = 0
			}
			level.Set(v)
		})
		state.mediaSlider(level, func() float64 { return 100 }, ink, ink, player, video).
			Label(msg.VolumeMedia).Tooltip(msg.VolumeMedia).Style(style.Width(60), style.Height(14)).
			OnChange(func() { state.setVolume(player, level.Peek()) })
		ui.Text(func() string {
			if player.Err() != nil {
				return "⚠"
			}
			clock := func(d time.Duration) string { return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60) }
			return clock(player.Position()) + " / " + clock(player.Duration())
		}).Style(style.FontSize(12), style.SingleLine(true), style.PaddingLeft(10))
		ui.Box().Style(style.Grow(1))
		rate := button(ui.ButtonBase().KeepFocus().Label(msg.PlaybackSpeed).Tooltip(msg.PlaybackSpeed)).
			Style(style.Padding(0, 8), style.MinWidth(32), style.Align(style.Center), style.Justify(style.Center))
		rate.Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%g×", settings.rate.Get()) }).
				Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
		})
		rate.PopoverMenuButton(func(m *ui.Menu) {
			for _, r := range playbackRates {
				m.Item(fmt.Sprintf("%g×", r)).Checked(settings.rate.Get() == r).OnClick(func() { state.setRate(player, r) })
			}
		})
		// On, it stays lit, under the pointer too.
		lit := style.Background(style.Palette.Accent)
		button(iconButton(toolbarIcons().loop, msg.LoopMedia)).Role(ui.RoleToggleButton).Checked(settings.loop.Get).
			Style(style.When(settings.loop.Get, style.Of(lit, style.Hover(lit), style.TextColor(style.RGB(255, 255, 255))))).
			OnClick(func() { state.toggleLoop(player) })
		if !video {
			return
		}
		icon, label := toolbarIcons().fullscreen, msg.FullScreenMedia
		if full {
			icon, label = toolbarIcons().close, msg.ExitFullScreen
		}
		button(iconButton(icon, label)).OnClick(func() { state.showFull(player, !full) })
	})
}

// mediaSlider is a thin line filled up to value, with a dot at it, which the
// pointer makes bigger. The player's keys act on it as on the picture.
func (state *editorState) mediaSlider(value *ui.Signal[float64], most func() float64, ink, fill style.Color,
	player *ui.VideoPlayer, video bool) ui.Element {
	over := ui.NewSignal(false)
	sl := ui.SliderBase(value, 0, most).FocusRing(false).Style(style.Cursor(style.CursorPointer))
	sl.OnHover(over.Set)
	state.playerKeys(sl, player, video)
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		thick, dot := float32(3), float32(9)
		if over.Peek() {
			thick, dot = 5, 13
		}
		at := r.W * float32(max(0, min(1, value.Peek()/most())))
		// Nothing is filled of a length not yet known.
		if most() <= unknownLength {
			at = 0
		}
		y := r.Y + (r.H-thick)/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.Alpha(0.3), thick/2)
		p.Fill(ui.Rect{X: r.X, Y: y, W: at, H: thick}, fill, thick/2)
		// The dot stays within the line's ends.
		x := r.X + min(max(at-dot/2, 0), r.W-dot)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-dot)/2, W: dot, H: dot}, fill, dot/2)
	})
	ui.Effect(func() {
		value.Get()
		over.Get()
		sl.Repaint()
	})
	return sl
}

// showFull shows a video over the whole window, or ends that.
func (state *editorState) showFull(player *ui.VideoPlayer, on bool) {
	if on {
		state.fullPlayer = player
	}
	state.fullOpen.Set(on)
}

// buildFullScreen is the video shown over the window, which Escape ends.
func buildFullScreen(state *editorState) {
	// The window follows however it ends, as by Escape.
	ui.Watch(state.fullOpen.Get, func(on, _ bool) {
		if state.opts.FullScreen != nil {
			state.opts.FullScreen(on)
		}
	})
	ui.DialogBase(state.fullOpen, func(back, panel ui.Element) {
		player := state.fullPlayer
		src := ""
		for s, p := range state.stands.players {
			if p == player {
				src = s
			}
		}
		if src == "" {
			state.fullOpen.Set(false)
			return
		}
		back.Style(style.Background(style.RGB(0, 0, 0)))
		panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Label(path.Base(src))
		screen := ui.Box().Style(style.Grow(1), style.MinHeight(0))
		screen.Children(func() { state.videoScreen(player, src, screen, true) })
	})
}
