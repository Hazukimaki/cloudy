package plugin

import (
	"context"

	"github.com/nya-owo/cloudy/internal/music"
)

type messages struct{ *Plugin }

func (s messages) Conversations(ctx context.Context, offset int) (music.ConversationsPage, error) {
	return result[music.ConversationsPage](ctx, s.Plugin, "cloudy.messages.conversations", args{"offset": offset})
}

func (s messages) History(ctx context.Context, user string, before int64) (music.HistoryPage, error) {
	return result[music.HistoryPage](ctx, s.Plugin, "cloudy.messages.history", args{"user": user, "before": before})
}

func (s messages) Send(ctx context.Context, user string, message music.Outgoing) error {
	return s.callContext(ctx, "cloudy.messages.send", args{"user": user, "message": message}, nil)
}

func (s messages) Read(ctx context.Context, user string) error {
	return s.callContext(ctx, "cloudy.messages.read", args{"user": user}, nil)
}

func (s messages) StickerGroups(ctx context.Context) ([]music.StickerGroup, error) {
	return result[[]music.StickerGroup](ctx, s.Plugin, "cloudy.messages.stickerGroups", args{})
}

func (s messages) StickerPage(ctx context.Context, group, cursor string) (music.StickerPage, error) {
	return result[music.StickerPage](ctx, s.Plugin, "cloudy.messages.stickerPage", args{"group": group, "cursor": cursor})
}

func (s messages) Emoji(ctx context.Context) ([]music.SmallEmoji, error) {
	return result[[]music.SmallEmoji](ctx, s.Plugin, "cloudy.messages.emoji", args{})
}

type together struct{ *Plugin }

func (s together) Status(ctx context.Context) (music.RoomState, error) {
	return result[music.RoomState](ctx, s.Plugin, "cloudy.together.status", args{})
}

func (s together) Create(ctx context.Context) (music.Room, error) {
	return result[music.Room](ctx, s.Plugin, "cloudy.together.create", args{})
}

func (s together) Parse(ctx context.Context, text string) (music.Invitation, error) {
	return result[music.Invitation](ctx, s.Plugin, "cloudy.together.parse", args{"text": text})
}

func (s together) Link(ctx context.Context, room, inviter, song string) (string, error) {
	return result[string](ctx, s.Plugin, "cloudy.together.link", args{"room": room, "inviter": inviter, "song": song})
}

func (s together) Check(ctx context.Context, room string) (music.RoomCheck, error) {
	return result[music.RoomCheck](ctx, s.Plugin, "cloudy.together.check", args{"room": room})
}

func (s together) Accept(ctx context.Context, room, inviter string) (music.Room, error) {
	return result[music.Room](ctx, s.Plugin, "cloudy.together.accept", args{"room": room, "inviter": inviter})
}

func (s together) Invite(ctx context.Context, room, user string) error {
	return s.callContext(ctx, "cloudy.together.invite", args{"room": room, "user": user}, nil)
}

func (s together) Sync(ctx context.Context, room string) (music.RoomSnapshot, error) {
	return result[music.RoomSnapshot](ctx, s.Plugin, "cloudy.together.sync", args{"room": room})
}

func (s together) Heartbeat(ctx context.Context, room, song string, playing bool, progress int64) (music.RoomBeat, error) {
	return result[music.RoomBeat](ctx, s.Plugin, "cloudy.together.heartbeat", args{"room": room, "song": song, "playing": playing, "progress": progress})
}

func (s together) Send(ctx context.Context, room string, report music.RoomReport) error {
	return s.callContext(ctx, "cloudy.together.send", args{"room": room, "report": report}, nil)
}

func (s together) Replace(ctx context.Context, room string, list music.RoomList) error {
	return s.callContext(ctx, "cloudy.together.replace", args{"room": room, "list": list}, nil)
}

func (s together) End(ctx context.Context, room string) (music.RoomTotals, error) {
	return result[music.RoomTotals](ctx, s.Plugin, "cloudy.together.end", args{"room": room})
}

type multiTogether struct{ *Plugin }

func (s multiTogether) MsgHistory(ctx context.Context, room, cursor, viewer string) (music.MultiChatPage, error) {
	return result[music.MultiChatPage](ctx, s.Plugin, "cloudy.multiTogether.msgHistory", args{"room": room, "cursor": cursor, "viewer": viewer})
}

func (s multiTogether) MsgSend(ctx context.Context, room, chatID, text, viewer string) error {
	return s.callContext(ctx, "cloudy.multiTogether.msgSend", args{"room": room, "chatId": chatID, "text": text, "viewer": viewer}, nil)
}

func (s multiTogether) Status(ctx context.Context) (music.MultiRoomState, error) {
	return result[music.MultiRoomState](ctx, s.Plugin, "cloudy.multiTogether.status", args{})
}

func (s multiTogether) Create(ctx context.Context, song string, nextSongs []string, playedMS int64, invite []string) (music.MultiRoomState, error) {
	return result[music.MultiRoomState](ctx, s.Plugin, "cloudy.multiTogether.create", args{
		"song": song, "nextSongs": nextSongs, "playedMs": playedMS, "invite": invite,
	})
}

func (s multiTogether) Parse(ctx context.Context, text string) (music.MultiInvitation, error) {
	return result[music.MultiInvitation](ctx, s.Plugin, "cloudy.multiTogether.parse", args{"text": text})
}

func (s multiTogether) Link(ctx context.Context, room, inviter string) (string, error) {
	return result[string](ctx, s.Plugin, "cloudy.multiTogether.link", args{"room": room, "inviter": inviter})
}

func (s multiTogether) Join(ctx context.Context, room, inviter string) (music.MultiRoomState, error) {
	return result[music.MultiRoomState](ctx, s.Plugin, "cloudy.multiTogether.join", args{"room": room, "inviter": inviter})
}

func (s multiTogether) Invite(ctx context.Context, room string, users []string) error {
	return s.callContext(ctx, "cloudy.multiTogether.invite", args{"room": room, "users": users}, nil)
}

func (s multiTogether) Heartbeat(ctx context.Context, room string) (music.MultiRoomBeat, error) {
	return result[music.MultiRoomBeat](ctx, s.Plugin, "cloudy.multiTogether.heartbeat", args{"room": room})
}

func (s multiTogether) WaitList(ctx context.Context, room string) ([]music.MultiRoomSong, error) {
	return result[[]music.MultiRoomSong](ctx, s.Plugin, "cloudy.multiTogether.waitList", args{"room": room})
}

func (s multiTogether) Friends(ctx context.Context) ([]music.User, error) {
	return result[[]music.User](ctx, s.Plugin, "cloudy.multiTogether.friends", args{})
}

func (s multiTogether) Members(ctx context.Context, room string) ([]music.User, error) {
	return result[[]music.User](ctx, s.Plugin, "cloudy.multiTogether.members", args{"room": room})
}

func (s multiTogether) Operate(ctx context.Context, room string, op music.MultiSongOp) (music.MultiSongOpResult, error) {
	return result[music.MultiSongOpResult](ctx, s.Plugin, "cloudy.multiTogether.operate", args{"room": room, "op": op})
}

func (s multiTogether) Leave(ctx context.Context, room string) error {
	return s.callContext(ctx, "cloudy.multiTogether.leave", args{"room": room}, nil)
}
