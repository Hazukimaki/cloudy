package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

func connectionsApp(t *testing.T, fetch func(music.Ref, music.ConnectionKind, string) (*music.ConnectionPage, error)) (*app, chan func()) {
	t.Helper()
	a := ownPageApp()
	ref := neteaseRef(9)
	a.route = route{page: pageUser, ref: ref}
	d := a.users[ref]
	d.user.CanListFollows, d.user.CanListFollowers = true, true
	d.subsLoading = 1
	main := make(chan func(), 8)
	a.testMain = func(f func()) { main <- f }
	old := fetchConnections
	t.Cleanup(func() { fetchConnections = old })
	fetchConnections = fetch
	return a, main
}

// The two counts open different lists. Visiting a person and going back
// preserves the list and its scroll, then back again goes to the profile.
func TestConnectionsNavigation(t *testing.T) {
	friend := music.User{ID: "10", Name: "海边的松树", Mutual: true}
	a, main := connectionsApp(t, func(ref music.Ref, k music.ConnectionKind, cursor string) (*music.ConnectionPage, error) {
		if ref != neteaseRef(9) || cursor != "" {
			t.Errorf("unexpected query %v %q", ref, cursor)
		}
		if k == music.UserFollowing {
			return &music.ConnectionPage{Users: []music.User{{ID: "11", Name: "小河"}}}, nil
		}
		return &music.ConnectionPage{Users: []music.User{friend}}, nil
	})
	profile := a.route
	a.users[neteaseRef(10)] = &userData{user: &friend}
	tt := ui.NewTester(a.view, 1100, 760)
	click := func(label string) {
		t.Helper()
		settle(tt)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("查看关注列表")
	drainNextMain(t, main)
	if a.route.connections != music.UserFollowing {
		t.Fatalf("following: %+v", a.route)
	}
	click("查看粉丝列表")
	drainNextMain(t, main)
	settle(tt)
	list := a.users[profile.ref].lists[music.UserFollowers]
	if a.route.connections != music.UserFollowers || len(list.users) != 1 || !tt.HasText("互相关注") {
		t.Fatalf("followers: %+v", list)
	}
	fans, at := a.route, a.pageScroll
	click(friend.Name)
	if a.route.page != pageUser || a.route.ref != neteaseRef(10) || a.route.connections != "" {
		t.Fatalf("person: %+v", a.route)
	}
	click("返回")
	if a.route != fans || a.pageScroll != at || a.users[profile.ref].lists[music.UserFollowers] != list {
		t.Fatal("lost the list after visiting a person")
	}
	click("返回主页")
	if a.route != profile || len(a.history) != 0 {
		t.Fatalf("back: %+v history %+v", a.route, a.history)
	}
}

// An unavailable count makes no request and someone else's list never
// reveals a relationship badge even when a source includes it.
func TestConnectionsVisibility(t *testing.T) {
	a, main := connectionsApp(t, func(_ music.Ref, k music.ConnectionKind, _ string) (*music.ConnectionPage, error) {
		if k != music.UserFollowers {
			t.Errorf("requested hidden %s", k)
		}
		return &music.ConnectionPage{Users: []music.User{{ID: "8", Name: "小树", Mutual: true}}}, nil
	})
	a.profile = &music.Account{ID: "1"}
	profile := a.route
	a.users[profile.ref].user.CanListFollows = false
	tt := ui.NewTester(a.view, 1100, 760)
	settle(tt)
	if tt.Click("查看关注列表") == nil || a.route != profile {
		t.Fatal("opened a hidden list")
	}
	if err := tt.Click("查看粉丝列表"); err != nil {
		t.Fatal(err)
	}
	drainNextMain(t, main)
	settle(tt)
	if !tt.HasText("小树") || tt.HasText("互相关注") {
		t.Fatal("wrong relationship on someone else's page")
	}
}

// A transient failure retries the same cursor. Overlap across pages
// shouldn't duplicate people, and losing access hides the earlier rows.
func TestConnectionsPagination(t *testing.T) {
	step := 0
	a, main := connectionsApp(t, func(_ music.Ref, _ music.ConnectionKind, cursor string) (*music.ConnectionPage, error) {
		want := []string{"", "one", "one", "two"}
		if step >= len(want) || cursor != want[step] {
			t.Errorf("page %d cursor %q", step, cursor)
			return nil, music.ErrUnavailable
		}
		step++
		switch step {
		case 1:
			return &music.ConnectionPage{Users: []music.User{{ID: "1"}, {ID: ""}}, Cursor: "one"}, nil
		case 2:
			return nil, music.ErrUnavailable
		case 3:
			return &music.ConnectionPage{Users: []music.User{{ID: "1"}, {ID: "2"}}, Cursor: "two"}, nil
		}
		return &music.ConnectionPage{Private: true}, nil
	})
	a.openConnections(a.route.ref, music.UserFollowers)
	r := a.route
	l := a.users[r.ref].lists[r.connections]
	a.moreConnections(r, l)
	drainNextMain(t, main)
	if len(l.users) != 1 || !l.page.more {
		t.Fatalf("first page: %+v", l)
	}
	a.moreConnections(r, l)
	drainNextMain(t, main)
	if l.page.err == "" || l.page.loading || len(l.users) != 1 {
		t.Fatalf("error: %+v", l)
	}
	a.moreConnections(r, l)
	drainNextMain(t, main)
	if len(l.users) != 2 || l.users[1].ID != "2" || l.page.err != "" {
		t.Fatalf("retry: %+v", l)
	}
	a.moreConnections(r, l)
	drainNextMain(t, main)
	if !l.private || len(l.users) != 0 || l.page.more {
		t.Fatalf("access withdrawn: %+v", l)
	}
}

// A reply belonging to a former account or to a closed and reopened list
// may not populate the current view.
func TestConnectionsLateReply(t *testing.T) {
	a, main := connectionsApp(t, func(_ music.Ref, _ music.ConnectionKind, _ string) (*music.ConnectionPage, error) {
		return &music.ConnectionPage{Users: []music.User{{ID: "1"}}, Cursor: "next"}, nil
	})
	d := a.users[a.route.ref]
	a.openConnections(a.route.ref, music.UserFollowing)
	old := d.lists[music.UserFollowing]
	answer := wait(t, main, "first page")
	a.back()
	a.openConnections(a.route.ref, music.UserFollowing)
	fresh := d.lists[music.UserFollowing]
	answer()
	a.accountGen++
	drainNextMain(t, main)
	if fresh == old || len(old.users) != 0 || len(fresh.users) != 0 {
		t.Fatal("stale results made it through")
	}
}

// A failed first request can be retried. Replacing the account's profile
// in one redraw must then remove the former account's rows.
func TestConnectionsRetryAndAccountChange(t *testing.T) {
	requests := 0
	a, main := connectionsApp(t, func(_ music.Ref, _ music.ConnectionKind, cursor string) (*music.ConnectionPage, error) {
		requests++
		if cursor != "" {
			t.Errorf("unexpected cursor %q", cursor)
		}
		if requests == 1 {
			return nil, music.ErrUnavailable
		}
		return &music.ConnectionPage{Users: []music.User{{ID: "12", Name: "山谷和回声", Mutual: true}}}, nil
	})
	tt := ui.NewTester(a.view, 1100, 760)
	for _, action := range []string{"查看粉丝列表", "重试"} {
		settle(tt)
		if err := tt.Click(action); err != nil {
			t.Fatal(err)
		}
		drainNextMain(t, main)
	}
	settle(tt)
	if requests != 2 || !tt.HasText("山谷和回声") {
		t.Fatal("retry did not restore the list")
	}
	a.accountGen++
	a.profile = &music.Account{ID: "2"}
	a.users[a.route.ref] = &userData{user: &music.User{ID: "9", Name: "听歌的人"}}
	a.redraw()
	settle(tt)
	if tt.HasText("山谷和回声") || tt.HasText("互相关注") {
		t.Fatal("previous account's list is still visible")
	}
}
