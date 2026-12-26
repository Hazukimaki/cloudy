package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/together"
)

// newMultiTogetherSession is the multi-person room session of an account.
var newMultiTogetherSession = func(me string) *together.MultiSession {
	ext := accountExtensions().MultiTogether
	if ext == nil {
		return nil
	}
	return together.NewMulti(ext, me, time.Now)
}

// hasMultiTogether reports whether the signed-in account's source supports
// multi-person listening rooms.
func (a *app) hasMultiTogether() bool {
	return a.together.ms != nil || accountExtensions().MultiTogether != nil
}

// inMultiTogether reports whether the listener is currently in a multi-person room.
func (a *app) inMultiTogether() bool {
	return a.together.in && a.together.multi
}

// togetherMultiIsHost reports whether the signed-in listener is the creator/host
// of the active multi-person room.
func (a *app) togetherMultiIsHost() bool {
	t := &a.together
	return t.in && t.multi && a.profile != nil && t.mroom.Creator != "" && t.mroom.Creator == a.profile.ID
}

// togetherMultiCanSwitch reports whether the listener may switch songs in the
// active multi-person room.
func (a *app) togetherMultiCanSwitch() bool {
	return a.togetherMultiIsHost() && a.together.mroom.Permission.SwitchSong
}

// togetherMultiCanTop reports whether the listener may top/promote queued songs
// in the active multi-person room.
func (a *app) togetherMultiCanTop() bool {
	return a.togetherMultiIsHost() && a.together.mroom.Permission.TopSong
}

// togetherMultiCanAdd reports whether the listener may request/add songs in the
// active multi-person room.
func (a *app) togetherMultiCanAdd() bool {
	t := &a.together
	return t.in && t.multi && (a.togetherMultiIsHost() || t.mroom.Permission.AddSong)
}

// controlNext advances to the next track, routing through the multi-person room
// when active so non-hosts cannot desync local playback.
func (a *app) controlNext() {
	if a.inMultiTogether() {
		if a.togetherMultiCanSwitch() {
			a.togetherMultiSwitchSong()
		} else {
			a.say("together", "仅房主可切歌")
		}
		return
	}
	a.pl.Next()
}

// controlPrev goes to the previous track, disabled in multi-person rooms whose
// server-driven queue only moves forward.
func (a *app) controlPrev() {
	if a.inMultiTogether() {
		a.say("together", "多人一起听不支持上一首")
		return
	}
	a.pl.Prev()
}

// controlCycleMode cycles playback mode, disabled in multi-person rooms.
func (a *app) controlCycleMode() {
	if a.inMultiTogether() {
		a.say("together", "多人一起听由房间队列控制播放顺序")
		return
	}
	a.say("mode", a.pl.CycleMode().Name())
}

// controlSeek seeks within the current track, disabled in multi-person rooms
// because playback progress is strictly synchronized by the server.
func (a *app) controlSeek(to time.Duration) {
	if a.inMultiTogether() {
		return
	}
	a.pl.Seek(to)
}

// togetherMultiInterceptTrack handles selecting a single track while in a
// multi-person room (for both host and non-host): instead of replacing local
// playback, a shareable song is recommended/added to the room.
func (a *app) togetherMultiInterceptTrack(tr music.Track) bool {
	if !a.inMultiTogether() {
		return false
	}
	if !shareable(&tr) {
		a.say("together", "多人一起听中不能直接播放其他歌曲，退出房间后再试")
		return true
	}
	if !a.togetherMultiCanAdd() {
		a.say("together", "当前多人房间暂不支持点歌")
		return true
	}
	a.togetherMultiAddSong(tr)
	return true
}

// togetherMultiBlockListPlay prevents starting a playlist, album, radio, or
// podcast while in a multi-person room (for both host and non-host).
func (a *app) togetherMultiBlockListPlay() bool {
	if !a.inMultiTogether() {
		return false
	}
	a.say("together", "多人一起听中不能直接播放歌单，请点选单曲推荐到房间")
	return true
}

// togetherMultiJumpQueue handles picking a queued song in Now Playing's 选歌
// wall or the mini queue while in a multi-person room.
func (a *app) togetherMultiJumpQueue(songID string) bool {
	if !a.inMultiTogether() {
		return false
	}
	if !a.togetherMultiCanSwitch() {
		a.say("together", "仅房主可切歌")
		return true
	}
	a.togetherMultiPlayQueued(songID)
	return true
}

// togetherMultiQueueEntry looks up songID in the room's upcoming queue.
func (a *app) togetherMultiQueueEntry(songID string) (int, music.MultiRoomSong, bool) {
	for i, ms := range a.together.mqueue {
		if ms.Song == songID {
			return i, ms, true
		}
	}
	return -1, music.MultiRoomSong{}, false
}

// togetherMultiPlayQueued lets the host switch the room to a queued song by
// topping it (if needed) and then switching.
func (a *app) togetherMultiPlayQueued(songID string) {
	if !a.inMultiTogether() {
		return
	}
	if !a.togetherMultiCanSwitch() {
		a.say("together", "仅房主可切歌")
		return
	}
	idx, entry, ok := a.togetherMultiQueueEntry(songID)
	if !ok {
		a.togetherMultiSwitchSong()
		return
	}
	if idx == 0 || entry.BizID == "" {
		a.togetherMultiSwitchSong()
		return
	}
	// Promote entry to the top of the room queue, then switch to it.
	t := &a.together
	if t.ms == nil || t.busy != "" {
		return
	}
	cur := t.mcur
	t.busy = "op"
	gen, ms := t.gen, t.ms
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		follow, msg, err := ms.Operate(ctx, music.MultiSongOp{Type: music.MultiOpTop, Song: entry.Song, BizID: entry.BizID})
		if err == nil && cur.Song != "" {
			if f2, m2, err2 := ms.Operate(ctx, music.MultiSongOp{Type: music.MultiOpSwitch, Song: cur.Song, BizID: cur.BizID}); err2 == nil {
				if f2 != nil {
					follow = f2
				}
				if m2 != "" {
					msg = m2
				}
			} else {
				err, msg = err2, m2
			}
		}
		room, hasRoom := ms.Room()
		a.post(func() {
			if gen != a.together.gen || !a.together.in || !a.together.multi {
				return
			}
			a.together.busy = ""
			if hasRoom {
				a.together.mroom = room
			}
			if follow != nil {
				a.togetherMultiFollow(gen, follow, false)
			}
			if err != nil {
				if errors.Is(err, together.ErrEnded) {
					end := togetherEnd{partner: "多人一起听", left: true, songs: int64(a.together.songs)}
					a.togetherLeft(end)
					return
				}
				if msg == "" {
					msg = music.Reason(err)
				}
				if msg == "" {
					msg = "切歌失败，稍后再试"
				}
				a.say("together", msg)
				return
			}
			if msg != "" {
				a.say("together", msg)
			} else {
				a.say("together", "已切歌")
			}
		})
	}()
	a.redraw()
}

// isMultiTogetherLink reports whether link is an explicit multi-person share URL.
func isMultiTogetherLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Host, "st.music.163.com") {
		return false
	}
	p := strings.TrimSuffix(u.Path, "/")
	return p == "/listen-together/multishare" || p == "/listen-together/multishare/index.html"
}

// togetherMultiCreate opens a multi-person listening room starting from tr (or
// what currently plays) and copies its invitation link, or invites invite if set.
func (a *app) togetherMultiCreate(tr *music.Track, invite string) {
	t := &a.together
	if t.ms == nil || t.busy != "" || t.in {
		return
	}
	var chosen *music.Track
	if tr != nil && shareable(tr) {
		copyTr := *tr
		chosen = &copyTr
	} else if cur := a.pl.Current(); shareable(cur) {
		copyCur := *cur
		chosen = &copyCur
	}
	if chosen == nil {
		a.say("together", "这首歌不能一起听，换一首"+accountSourceName()+"上的歌试试")
		return
	}
	// Clear every song in the playback queue except the selected song.
	pos := time.Duration(0)
	if cur := a.pl.Current(); cur != nil && cur.Ref() == chosen.Ref() {
		pos = a.pl.Position()
	}
	t.applying = true
	a.pl.Share([]music.Track{*chosen}, nil, player.ModeLoop, 0, pos, true)
	t.applying = false
	var invites []string
	if invite != "" {
		invites = []string{invite}
	}
	t.busy = "create"
	gen, ms := t.gen, t.ms
	songID := chosen.ID
	go func() {
		room, follow, err := ms.Create(songID, nil, pos, invites)
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if err != nil || room.ID == "" {
				var msg string
				if errors.Is(err, music.ErrRefused) {
					msg = music.Reason(err)
				}
				if msg == "" {
					msg = "没能建好多人房间，稍后再试"
				}
				a.say("together", msg)
				return
			}
			a.togetherMultiEnter(room, follow, false)
			if invite != "" {
				a.together.invited[invite] = true
				a.say("together", "已创建多人一起听并发出邀请")
				return
			}
			a.togetherCopyLink()
		})
	}()
	a.redraw()
}

// togetherMultiJoin joins the multi-person room named by link.
func (a *app) togetherMultiJoin(link string) {
	t := &a.together
	if t.ms == nil || t.busy != "" || t.in {
		return
	}
	t.busy = "join"
	gen, ms := t.gen, t.ms
	go func() {
		room, follow, err := ms.Join(link)
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			switch {
			case errors.Is(err, music.ErrFollowRoom):
				a.say("together", "这是跟听房间的链接，暂不支持加入")
			case errors.Is(err, music.ErrRefused):
				msg := music.Reason(err)
				if msg == "" {
					msg = "加入多人房间失败"
				}
				a.say("together", msg)
			case err != nil || room.ID == "":
				a.say("together", "加入失败：链接可能已经过期，请对方重新发一次")
			default:
				a.together.pasting, a.together.link, a.together.clip = false, "", ""
				a.togetherMultiEnter(room, follow, false)
				a.say("together", "已加入多人一起听")
			}
		})
	}()
	a.redraw()
}

// togetherMultiInvite invites a friend into the active multi-person room.
func (a *app) togetherMultiInvite(user string) {
	t := &a.together
	if !t.in || !t.multi || t.ms == nil || t.invited[user] || t.busy != "" {
		return
	}
	t.busy = "invite"
	gen, ms := t.gen, t.ms
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := ms.Invite(ctx, []string{user})
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if err != nil {
				a.say("together", "邀请没发出去，可以复制链接发给对方")
				return
			}
			a.together.invited[user] = true
			a.say("together", "已邀请，对方会在私信里收到")
		})
	}()
	a.redraw()
}

// togetherMultiLeave leaves the active multi-person room.
func (a *app) togetherMultiLeave() {
	t := &a.together
	if !t.in || !t.multi || t.busy == "leave" {
		return
	}
	t.busy = "leave"
	a.togetherStop()
	t.gen++
	gen, ms := t.gen, t.ms
	end := togetherEnd{
		partner: "多人一起听",
		songs:   int64(t.songs),
	}
	if !t.since.IsZero() {
		end.length = time.Since(t.since)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		done := make(chan time.Duration, 1)
		go func() {
			d, _ := ms.Leave(ctx)
			done <- d
		}()
		var d time.Duration
		select {
		case d = <-done:
		case <-ctx.Done():
		}
		expired := ctx.Err() != nil
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			if expired && a.profile != nil {
				a.together.ms = newMultiTogetherSession(a.profile.ID)
			}
			a.together.busy = ""
			if d > end.length {
				end.length = d
			}
			a.togetherLeft(end)
		})
	}()
	a.redraw()
}

// togetherMultiEnter enters room and starts its polling loop.
func (a *app) togetherMultiEnter(room together.MultiRoom, follow *together.MultiFollow, quiet bool) {
	t := &a.together
	a.togetherStop()
	t.in, t.multi, t.mroom, t.fresh, t.mlocalPaused = true, true, room, true, false
	t.mcur, t.mqueue = music.MultiRoomSong{}, nil
	if t.mtracks == nil {
		t.mtracks = map[string]music.Track{}
	}
	if t.invited == nil {
		t.invited = map[string]bool{}
	}
	t.since = time.Now()
	if room.OnlineSeconds > 0 {
		t.since = t.since.Add(-time.Duration(room.OnlineSeconds) * time.Second)
	}
	t.songs = 1
	t.stop = make(chan struct{})
	go a.togetherMultiLoop(t.gen, t.ms, t.stop)
	if follow != nil {
		a.togetherMultiFollow(t.gen, follow, true)
		t.fresh = false
	}
	if quiet {
		a.say("together", "多人一起听还在继续")
	}
	a.redraw()
}

// togetherMultiLoop polls the multi-person room on its schedule.
func (a *app) togetherMultiLoop(gen int, ms *together.MultiSession, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(ms.Delay()):
		}
		select {
		case <-stop:
			return
		default:
		}
		f, err := ms.Poll()
		room, ok := ms.Room()
		slow := ms.Delay() > 4*time.Second
		a.onMain(func() { a.togetherMultiPolled(gen, f, err, room, ok, slow) })
	}
}

func (a *app) togetherMultiPolled(gen int, f *together.MultiFollow, err error, room together.MultiRoom, ok, slow bool) {
	t := &a.together
	if gen != t.gen || !t.in || !t.multi {
		return
	}
	if errors.Is(err, together.ErrEnded) {
		end := togetherEnd{partner: "多人一起听", left: true, songs: int64(t.songs)}
		if !t.since.IsZero() {
			end.length = time.Since(t.since)
		}
		a.togetherLeft(end)
		return
	}
	changed := t.unstable != slow || (ok && !sameMultiRoom(t.mroom, room))
	t.unstable = slow
	if ok {
		prevCount := t.mroom.OnlineCount
		t.mroom = room
		if prevCount <= 1 && room.OnlineCount > 1 {
			a.say("together", fmt.Sprintf("已有 %d 人一起听", room.OnlineCount))
		}
	}
	if f != nil {
		a.togetherMultiFollow(gen, f, t.fresh)
		t.fresh = false
	}
	if changed {
		a.redraw()
	}
}

func sameMultiRoom(a, b together.MultiRoom) bool {
	if a.ID != b.ID || a.OnlineCount != b.OnlineCount || a.StatusText != b.StatusText ||
		a.Permission != b.Permission || len(a.Members) != len(b.Members) ||
		!a.NextAddAt.Equal(b.NextAddAt) {
		return false
	}
	for i := range a.Members {
		if a.Members[i] != b.Members[i] {
			return false
		}
	}
	return true
}

// togetherMultiFollow resolves any unknown tracks in f and applies them to the player.
func (a *app) togetherMultiFollow(gen int, f *together.MultiFollow, fresh bool) {
	if f == nil || f.Play.Song == "" {
		return
	}
	t := &a.together
	if t.mtracks == nil {
		t.mtracks = map[string]music.Track{}
	}
	for _, tr := range a.pl.Queue() {
		if shareable(&tr) {
			t.mtracks[tr.ID] = tr
		}
	}
	var ids []string
	ids = append(ids, f.Play.Song)
	for _, ns := range f.Next {
		if ns.Song != "" {
			ids = append(ids, ns.Song)
		}
	}
	var missing []string
	for _, id := range ids {
		if _, ok := t.mtracks[id]; !ok && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		go func() {
			tracks, err := sourceDetails(accountSource(), missing)
			a.post(func() {
				if gen != a.together.gen || !a.together.in || !a.together.multi {
					return
				}
				if err != nil && len(tracks) == 0 {
					a.say("together", "房间里的歌没能载入，稍后会再试")
					return
				}
				if a.together.mtracks == nil {
					a.together.mtracks = map[string]music.Track{}
				}
				for _, tr := range tracks {
					a.together.mtracks[tr.ID] = tr
				}
				a.togetherMultiPlay(f, fresh)
			})
		}()
		return
	}
	a.togetherMultiPlay(f, fresh)
}

func (a *app) togetherMultiPlay(f *together.MultiFollow, fresh bool) {
	t := &a.together
	if !t.in || !t.multi || f == nil || f.Play.Song == "" {
		return
	}
	prevSong := t.mcur.Song
	t.mcur = f.Play
	t.mqueue = slices.Clone(f.Next)

	tracks := make([]music.Track, 0, 1+len(f.Next))
	seen := map[string]bool{}
	if tr, ok := t.mtracks[f.Play.Song]; ok {
		tracks = append(tracks, tr)
		seen[tr.ID] = true
	}
	for _, ns := range f.Next {
		if tr, ok := t.mtracks[ns.Song]; ok && !seen[tr.ID] {
			tracks = append(tracks, tr)
			seen[tr.ID] = true
		}
	}

	if len(tracks) > 0 {
		t.applying = true
		defer func() { t.applying = false }()

		cur := a.pl.Current()
		curID := roomSong(cur)
		playing := !t.mlocalPaused
		if f.SongChanged || f.ListChanged || curID != f.Play.Song || fresh {
			a.pl.Share(tracks, nil, player.ModeLoop, 0, f.Position, playing)
		} else if playing && f.ForceSync {
			if d := a.pl.Position() - f.Position; !a.pl.Loading() && (d > 2500*time.Millisecond || d < -2500*time.Millisecond) {
				a.pl.Seek(f.Position)
			}
			if !a.pl.Playing() {
				a.pl.SetPlaying(true)
			}
		}
		if prevSong != "" && prevSong != f.Play.Song && !fresh {
			t.songs++
			if tr, ok := t.mtracks[f.Play.Song]; ok && tr.Name != "" {
				a.say("together", "房间切到了《"+tr.Name+"》")
			}
		}
	}
	a.redraw()
}

// togetherMultiResumeSync clears a local pause and jumps back to the room's live clock.
func (a *app) togetherMultiResumeSync() {
	t := &a.together
	if !t.in || !t.multi || t.ms == nil {
		return
	}
	t.mlocalPaused = false
	song, pos, _ := t.ms.Position()
	if song != "" {
		t.applying = true
		if cur := a.pl.Current(); cur != nil && roomSong(cur) == song {
			a.pl.Seek(pos)
			a.pl.SetPlaying(true)
		} else if tr, ok := t.mtracks[song]; ok {
			a.pl.Share([]music.Track{tr}, nil, player.ModeLoop, 0, pos, true)
		}
		t.applying = false
	}
	a.redraw()
}

// togetherMultiOperate sends a song operation (ADD, TOP, LIKE, SWITCH) to the room.
func (a *app) togetherMultiOperate(op music.MultiSongOp, okMsg string) {
	t := &a.together
	if !t.in || !t.multi || t.ms == nil || t.busy != "" {
		return
	}
	t.busy = "op"
	gen, ms := t.gen, t.ms
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		follow, msg, err := ms.Operate(ctx, op)
		room, hasRoom := ms.Room()
		a.post(func() {
			if gen != a.together.gen || !a.together.in || !a.together.multi {
				return
			}
			a.together.busy = ""
			if hasRoom {
				a.together.mroom = room
			}
			if follow != nil {
				a.togetherMultiFollow(gen, follow, false)
			}
			if err != nil {
				if errors.Is(err, together.ErrEnded) {
					end := togetherEnd{partner: "多人一起听", left: true, songs: int64(a.together.songs)}
					a.togetherLeft(end)
					return
				}
				if msg == "" {
					msg = music.Reason(err)
				}
				if msg == "" {
					msg = "操作失败，稍后再试"
				}
				a.say("together", msg)
				return
			}
			if msg != "" {
				a.say("together", msg)
			} else if okMsg != "" {
				a.say("together", okMsg)
			}
		})
	}()
	a.redraw()
}

func (a *app) togetherMultiAddSong(tr music.Track) {
	if !shareable(&tr) {
		a.say("together", "这首歌不能点到一起听里")
		return
	}
	if a.together.mtracks == nil {
		a.together.mtracks = map[string]music.Track{}
	}
	a.together.mtracks[tr.ID] = tr
	a.togetherMultiOperate(music.MultiSongOp{Type: music.MultiOpAdd, Song: tr.ID}, "已点歌《"+tr.Name+"》")
}

func (a *app) togetherMultiTopSong(s music.MultiRoomSong) {
	if s.Song == "" || s.BizID == "" {
		return
	}
	name := s.Song
	if tr, ok := a.together.mtracks[s.Song]; ok && tr.Name != "" {
		name = "《" + tr.Name + "》"
	}
	a.togetherMultiOperate(music.MultiSongOp{Type: music.MultiOpTop, Song: s.Song, BizID: s.BizID}, "已顶歌 "+name)
}

func (a *app) togetherMultiSwitchSong() {
	cur := a.together.mcur
	if cur.Song == "" {
		return
	}
	a.togetherMultiOperate(music.MultiSongOp{Type: music.MultiOpSwitch, Song: cur.Song, BizID: cur.BizID}, "已切歌")
}

func (a *app) togetherMultiLikeSong() {
	cur := a.together.mcur
	if cur.Song == "" {
		return
	}
	a.togetherMultiOperate(music.MultiSongOp{Type: music.MultiOpLike, Song: cur.Song, BizID: cur.BizID}, "已点赞当前歌曲")
}

// togetherMultiTrackName returns the display title (and artist) for a song ID in the room.
func (a *app) togetherMultiTrackName(songID string) (string, string) {
	if tr, ok := a.together.mtracks[songID]; ok {
		return tr.Name, tr.ArtistNames()
	}
	if cur := a.pl.Current(); cur != nil && roomSong(cur) == songID {
		return cur.Name, cur.ArtistNames()
	}
	return "歌曲 " + songID, ""
}

// togetherMultiPeers returns members of the multi-person room other than the listener.
func (a *app) togetherMultiPeers() []music.User {
	t := &a.together
	if !t.in || !t.multi {
		return nil
	}
	var out []music.User
	for _, m := range t.mroom.Members {
		if a.profile != nil && m.ID == a.profile.ID {
			continue
		}
		out = append(out, m)
	}
	return out
}
