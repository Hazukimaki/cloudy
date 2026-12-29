package app

import (
	"errors"

	"github.com/nya-owo/cloudy/internal/music"
)

// Keep the two cursors apart. A list stays where it was when the listener
// returns from a person's profile, but opening it anew asks the source again.
type connectionList struct {
	page            paged
	users           []music.User
	seen            map[string]bool
	cursor          string
	private, signIn bool
}

func canList(u *music.User, kind music.ConnectionKind) bool {
	return u != nil && (kind == music.UserFollowing && u.CanListFollows ||
		kind == music.UserFollowers && u.CanListFollowers)
}

func (a *app) openConnections(ref music.Ref, kind music.ConnectionKind) {
	d := a.users[ref]
	if d == nil || !canList(d.user, kind) || a.route.page != pageUser || a.route.ref != ref || a.route.connections == kind {
		return
	}
	r := route{page: pageUser, ref: ref, connections: kind}
	if a.route.connections == "" {
		d.lists = nil
		a.open(r)
		return
	}
	// Switching tabs shouldn't add another step back to the profile.
	a.forward = nil
	a.show(r)
}

func (a *app) startConnections(r route, d *userData) {
	if !canList(d.user, r.connections) || d.lists[r.connections] != nil {
		return
	}
	if d.lists == nil {
		d.lists = make(map[music.ConnectionKind]*connectionList)
	}
	list := &connectionList{seen: make(map[string]bool)}
	d.lists[r.connections] = list
	a.moreConnections(r, list)
}

const connectionsLimit = 30

var fetchConnections = sourceConnections

func sourceConnections(ref music.Ref, kind music.ConnectionKind, cursor string) (*music.ConnectionPage, error) {
	s, ok := sourceExtensions(ref).Social.(music.SocialConnections)
	if !ok {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return s.Connections(ctx, ref.ID, kind, connectionsLimit, cursor)
}

func (a *app) moreConnections(r route, list *connectionList) {
	d := a.users[r.ref]
	if a.route != r || d == nil || d.lists[r.connections] != list || !canList(d.user, r.connections) || list.page.loading ||
		list.page.loaded && !list.page.more || list.private || list.signIn {
		return
	}
	list.page.loading, list.page.err = true, ""
	gen, cursor, fetch := a.accountGen, list.cursor, fetchConnections
	go func() {
		p, err := fetch(r.ref, r.connections, cursor)
		a.post(func() {
			if gen != a.accountGen || a.users[r.ref] != d || d.lists[r.connections] != list {
				return
			}
			list.page.loading = false
			switch {
			case errors.Is(err, music.ErrSignIn):
				*list = connectionList{signIn: true}
			case errors.Is(err, music.ErrRefused) || errors.Is(err, music.ErrUnsupported) || p != nil && p.Private:
				// A later page may report a change in visibility. Don't leave
				// the previous rows on screen.
				*list = connectionList{private: true}
			case err != nil || p == nil:
				list.page.err = "列表加载失败"
			default:
				before := len(list.users)
				for _, u := range p.Users {
					if u.ID == "" || list.seen[u.ID] {
						continue
					}
					list.seen[u.ID] = true
					list.users = append(list.users, u)
				}
				list.page.loaded = true
				// A repeated page must not keep the footer requesting it.
				list.page.more = len(list.users) > before && p.Cursor != "" && p.Cursor != cursor
				list.cursor = p.Cursor
			}
		})
	}()
}
