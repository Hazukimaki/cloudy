package together

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

const (
	multiPollEvery   = 2 * time.Second
	multiStatusEvery = 6 * time.Second
	multiDriftLimit  = 3 * time.Second
)

// MultiFollow is what a multi-person room asks of the player here. Unlike a
// two-person room, playback runs on the room's clock continuously: there is no
// shared pause or scrub.
type MultiFollow struct {
	Play        music.MultiRoomSong
	Next        []music.MultiRoomSong
	Position    time.Duration
	Duration    time.Duration
	Version     int64
	ForceSync   bool
	SongChanged bool
	ListChanged bool
}

// MultiRoom is the multi-person room the listener is currently in.
type MultiRoom struct {
	ID            string
	Creator       string
	Type          string
	OnlineCount   int
	Members       []music.User
	StatusText    string
	Permission    music.MultiRoomPermission
	OnlineSeconds int64
	NextAddAt     time.Time
}

// MultiSession keeps a player in step with a multi-person listening room of a
// source's MultiTogether group. Its methods are safe for concurrent use.
type MultiSession struct {
	api music.MultiTogether
	me  string
	now func() time.Time

	mu         sync.Mutex
	room       MultiRoom
	version    int64
	playSong   string
	playBizID  string
	nextKey    string
	playPos    time.Duration
	playDur    time.Duration
	playAt     time.Time
	nextStatus time.Time
	failures   int
}

// NewMulti starts a multi-person room session for the account me.
func NewMulti(api music.MultiTogether, me string, now func() time.Time) *MultiSession {
	return &MultiSession{api: api, me: me, now: now}
}

// Room returns the current multi-person room, and whether the session is in one.
func (s *MultiSession) Room() (MultiRoom, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.room
	r.Members = slices.Clone(r.Members)
	return r, r.ID != ""
}

// Position estimates where the room's current song is at now.
func (s *MultiSession) Position() (song string, pos, dur time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" || s.playSong == "" {
		return "", 0, 0
	}
	p := s.playPos
	if !s.playAt.IsZero() {
		if dt := s.now().Sub(s.playAt); dt > 0 {
			p += dt
		}
	}
	if s.playDur > 0 && p > s.playDur {
		p = s.playDur
	}
	return s.playSong, p, s.playDur
}

// Delay is how long to wait before the next Poll: 2 s, backing off on failures.
func (s *MultiSession) Delay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := multiPollEvery
	for i := 0; i < s.failures && d < maxDelay; i++ {
		d *= 2
	}
	return min(d, maxDelay)
}

// Restore finds a multi-person room the account is already in.
func (s *MultiSession) Restore() (MultiRoom, *MultiFollow, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sent := s.now()
	st, err := s.api.Status(context.Background())
	if err != nil || st.Room == nil || st.Room.ID == "" || st.Room.Closed {
		return MultiRoom{}, nil, false, err
	}
	got := s.now()
	s.attach(st, got)
	f := s.applyPlayback(st.Playback, halfRTT(sent, got), true)
	return s.cloneRoomLocked(), f, true, nil
}

// Create opens a multi-person room starting at song, or takes up one the
// account is already in.
func (s *MultiSession) Create(song string, nextSongs []string, played time.Duration, invite []string) (MultiRoom, *MultiFollow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.cloneRoomLocked(), nil, ErrInRoom
	}
	sent := s.now()
	st, err := s.api.Status(context.Background())
	if err != nil {
		return MultiRoom{}, nil, err
	}
	if st.Room != nil && st.Room.ID != "" && !st.Room.Closed {
		got := s.now()
		s.attach(st, got)
		f := s.applyPlayback(st.Playback, halfRTT(sent, got), true)
		return s.cloneRoomLocked(), f, nil
	}
	sent = s.now()
	st, err = s.api.Create(context.Background(), song, nextSongs, max(played.Milliseconds(), 0), invite)
	if err != nil {
		return MultiRoom{}, nil, err
	}
	if st.Room == nil || st.Room.ID == "" {
		return MultiRoom{}, nil, errors.New("together: empty multi room")
	}
	got := s.now()
	s.attach(st, got)
	f := s.applyPlayback(st.Playback, halfRTT(sent, got), true)
	return s.cloneRoomLocked(), f, nil
}

// Join joins the multi-person room named by link.
func (s *MultiSession) Join(link string) (MultiRoom, *MultiFollow, error) {
	inv, err := s.api.Parse(context.Background(), link)
	if err != nil {
		return MultiRoom{}, nil, err
	}
	if inv.Follow {
		return MultiRoom{}, nil, music.ErrFollowRoom
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.cloneRoomLocked(), nil, ErrInRoom
	}
	sent := s.now()
	st, err := s.api.Status(context.Background())
	if err != nil {
		return MultiRoom{}, nil, err
	}
	if st.Room != nil && st.Room.ID != "" && !st.Room.Closed {
		if st.Room.ID != inv.Room {
			return MultiRoom{}, nil, ErrInRoom
		}
		got := s.now()
		s.attach(st, got)
		f := s.applyPlayback(st.Playback, halfRTT(sent, got), true)
		return s.cloneRoomLocked(), f, nil
	}
	sent = s.now()
	st, err = s.api.Join(context.Background(), inv.Room, inv.Inviter)
	if err != nil {
		return MultiRoom{}, nil, err
	}
	if st.Room == nil || st.Room.ID == "" {
		return MultiRoom{}, nil, errors.New("together: empty multi room")
	}
	got := s.now()
	s.attach(st, got)
	f := s.applyPlayback(st.Playback, halfRTT(sent, got), true)
	return s.cloneRoomLocked(), f, nil
}

// Invite invites users into the current multi-person room.
func (s *MultiSession) Invite(ctx context.Context, users []string) error {
	s.mu.Lock()
	id := s.room.ID
	s.mu.Unlock()
	if id == "" || len(users) == 0 {
		return nil
	}
	return s.api.Invite(ctx, id, users)
}

// Link returns the shareable invitation link for the current multi-person room.
func (s *MultiSession) Link(ctx context.Context) (string, error) {
	s.mu.Lock()
	id := s.room.ID
	s.mu.Unlock()
	if id == "" {
		return "", ErrEnded
	}
	return s.api.Link(ctx, id, s.me)
}

// Operate performs a song operation (ADD, TOP, LIKE, SWITCH) in the current room.
// Any updated playback snapshot returned by the server is applied immediately.
func (s *MultiSession) Operate(ctx context.Context, op music.MultiSongOp) (*MultiFollow, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return nil, "", ErrEnded
	}
	sent := s.now()
	res, err := s.api.Operate(ctx, s.room.ID, op)
	if err != nil {
		return nil, "", s.fail(err)
	}
	got := s.now()
	if res.NextAddMS > 0 {
		s.room.NextAddAt = got.Add(time.Duration(res.NextAddMS) * time.Millisecond)
	} else if op.Type == music.MultiOpAdd && res.OK {
		s.room.NextAddAt = time.Time{}
	}
	var f *MultiFollow
	if res.Playback != nil {
		f = s.applyPlayback(res.Playback, halfRTT(sent, got), op.Type == music.MultiOpSwitch)
	}
	if !res.OK {
		msg := res.Message
		if msg == "" {
			msg = "操作未能完成"
		}
		return f, msg, music.Fail(music.ErrRefused, msg)
	}
	return f, res.Message, nil
}

// Poll refreshes playback state via heartbeat and periodically refreshes room
// members and permissions via Status. ErrEnded means the room is gone.
func (s *MultiSession) Poll() (*MultiFollow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return nil, nil
	}
	now := s.now()
	var f *MultiFollow
	if !now.Before(s.nextStatus) {
		sent := s.now()
		st, err := s.api.Status(context.Background())
		if err != nil {
			return nil, s.fail(err)
		}
		if st.Room == nil || st.Room.ID != s.room.ID || st.Room.Closed {
			s.reset()
			return nil, ErrEnded
		}
		got := s.now()
		s.attach(st, got)
		s.nextStatus = got.Add(multiStatusEvery)
		if st.Playback != nil {
			f = s.applyPlayback(st.Playback, halfRTT(sent, got), false)
		}
	}
	sent := s.now()
	beat, err := s.api.Heartbeat(context.Background(), s.room.ID)
	if err != nil {
		return nil, s.fail(err)
	}
	got := s.now()
	if beat.Closed {
		s.reset()
		return nil, ErrEnded
	}
	if beat.OnlineSeconds > s.room.OnlineSeconds {
		s.room.OnlineSeconds = beat.OnlineSeconds
	}
	if beat.NextAddMS > 0 {
		s.room.NextAddAt = got.Add(time.Duration(beat.NextAddMS) * time.Millisecond)
	} else {
		s.room.NextAddAt = time.Time{}
	}
	if beat.Playback != nil {
		if bf := s.applyPlayback(beat.Playback, halfRTT(sent, got), false); bf != nil {
			f = bf
		}
	}
	s.failures = 0
	return f, nil
}

// Leave exits the current multi-person room and returns the server's tracked
// listening duration.
func (s *MultiSession) Leave(ctx context.Context) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return 0, nil
	}
	id := s.room.ID
	dur := time.Duration(s.room.OnlineSeconds) * time.Second
	s.reset()
	return dur, s.api.Leave(ctx, id)
}

// Forget drops the room locally without calling the server.
func (s *MultiSession) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
}

func (s *MultiSession) attach(st music.MultiRoomState, now time.Time) {
	r := st.Room
	if r == nil {
		return
	}
	if r.ID != s.room.ID {
		s.reset()
		s.room.ID = r.ID
		s.nextStatus = now.Add(multiStatusEvery)
	}
	s.room.Creator = r.Creator
	s.room.Type = r.Type
	s.room.OnlineCount = max(r.OnlineCount, len(r.Users))
	if r.Users != nil {
		s.room.Members = slices.Clone(r.Users)
	}
	s.room.StatusText = r.StatusText
	s.room.Permission = r.Permission
	if st.OnlineSeconds > s.room.OnlineSeconds {
		s.room.OnlineSeconds = st.OnlineSeconds
	}
	if st.NextAddMS > 0 {
		s.room.NextAddAt = now.Add(time.Duration(st.NextAddMS) * time.Millisecond)
	} else {
		s.room.NextAddAt = time.Time{}
	}
}

func (s *MultiSession) applyPlayback(p *music.MultiRoomPlayback, rttHalf time.Duration, force bool) *MultiFollow {
	if p == nil || p.Play == nil || p.Play.Song == "" {
		return nil
	}
	// Ignore strictly older snapshots unless this is an explicit force refresh.
	if !force && p.Version > 0 && s.version > 0 && p.Version < s.version {
		return nil
	}
	now := s.now()
	pos := time.Duration(max(p.PlayedMS, 0))*time.Millisecond + rttHalf
	dur := time.Duration(max(p.DurationMS, 0)) * time.Millisecond
	if dur > 0 && pos > dur {
		pos = dur
	}
	songChanged := p.Play.Song != s.playSong || (p.Play.BizID != "" && p.Play.BizID != s.playBizID)
	nk := multiNextKey(p.Next)
	listChanged := nk != s.nextKey

	// Check whether our estimated clock drifted too far from the server's clock.
	drifted := false
	if !songChanged && !s.playAt.IsZero() {
		est := s.playPos + now.Sub(s.playAt)
		if d := est - pos; d > multiDriftLimit || d < -multiDriftLimit {
			drifted = true
		}
	}

	s.version = max(s.version, p.Version)
	s.playSong = p.Play.Song
	s.playBizID = p.Play.BizID
	s.nextKey = nk
	s.playPos = pos
	s.playDur = dur
	s.playAt = now

	if !force && !songChanged && !listChanged && !p.ForceSync && !drifted {
		return nil
	}
	return &MultiFollow{
		Play:        *p.Play,
		Next:        slices.Clone(p.Next),
		Position:    pos,
		Duration:    dur,
		Version:     p.Version,
		ForceSync:   force || p.ForceSync || drifted,
		SongChanged: songChanged,
		ListChanged: listChanged,
	}
}

func (s *MultiSession) cloneRoomLocked() MultiRoom {
	r := s.room
	r.Members = slices.Clone(r.Members)
	return r
}

func (s *MultiSession) reset() {
	s.room = MultiRoom{}
	s.version = 0
	s.playSong, s.playBizID, s.nextKey = "", "", ""
	s.playPos, s.playDur, s.playAt = 0, 0, time.Time{}
	s.nextStatus = time.Time{}
	s.failures = 0
}

func (s *MultiSession) fail(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, music.ErrRoomEnded) {
		s.reset()
		return ErrEnded
	}
	s.failures++
	return err
}

func halfRTT(sent, got time.Time) time.Duration {
	if d := got.Sub(sent); d > 0 && d < 10*time.Second {
		return d / 2
	}
	return 0
}

func multiNextKey(list []music.MultiRoomSong) string {
	if len(list) == 0 {
		return ""
	}
	out := make([]byte, 0, len(list)*16)
	for _, s := range list {
		out = append(out, s.Song...)
		out = append(out, ':')
		out = append(out, s.BizID...)
		out = append(out, ',')
	}
	return string(out)
}

// String shows the multi-person room for logs.
func (r MultiRoom) String() string {
	return fmt.Sprintf("multi room %s creator %s online %d members %d", r.ID, r.Creator, r.OnlineCount, len(r.Members))
}
