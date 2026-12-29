package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The number and its label make one target. A source may only supply
// counts, or the viewer may not have permission to open a list.
func (a *app) profileCounts(ref music.Ref, d *userData) {
	u := d.user
	stat := func(kind music.ConnectionKind, label string, n int) {
		words := count(n) + " " + label
		if !canList(u, kind) {
			ui.Text(words).Style(s.FontSize(13), s.TextColor(pal.muted), s.PaddingX(6))
			return
		}
		b := ui.ButtonBase().Label("查看"+label+"列表").Description(words).Style(s.Height(28), s.PaddingX(6), s.Radius(8),
			s.Align(s.Center), s.TextColor(pal.muted), s.Hover(s.TextColor(pal.text), s.Background(pal.hover)), turnColors, a.pressTo(0.96))
		if a.route.connections == kind {
			b.AccessSelected(true).Style(s.TextColor(pal.accent), s.FontWeight(600))
		}
		b.Children(func() { ui.Text(words).Style(s.FontSize(13), s.SingleLine(true)) })
		b.OnClick(func() { a.openConnections(ref, kind) })
	}
	ui.Row().Style(s.Align(s.Center), s.Margin(-4, 0, -4, -6)).Children(func() {
		stat(music.UserFollowing, "关注", u.Follows)
		ui.Text("·").Style(s.FontSize(13), s.TextColor(pal.muted))
		stat(music.UserFollowers, "粉丝", u.Followers)
	})
}

func (a *app) profileConnections(ref music.Ref, d *userData, kind music.ConnectionKind) {
	r := route{page: pageUser, ref: ref, connections: kind}
	title, empty := "关注列表", "暂无关注"
	if kind == music.UserFollowers {
		title, empty = "粉丝列表", "暂无粉丝"
	}
	// Keep room for the list on a small or zoomed window. Both counts
	// stay here so the listener can switch without going back.
	ui.Row().Style(s.Align(s.Center), s.Gap(16)).Children(func() {
		a.cover(d.user.ImageURL, 200, 72, 36)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			ui.Text(d.user.Name).Style(s.FontSize(22), s.FontWeight(700), s.LetterSpacing(-0.3), s.SingleLine(true))
			a.profileCounts(ref, d)
		})
		b := ui.ButtonBase().Label("返回主页").Style(s.Shrink(0), s.Padding(6, 10), s.Gap(4), s.Radius(8), s.Align(s.Center),
			s.TextColor(pal.muted), s.Hover(s.Background(pal.hover), s.TextColor(pal.text)), turnColors, a.pressTo(0.96))
		b.Children(func() {
			ui.Icon(iconBack).Style(square(14))
			ui.Text("返回主页").Style(s.FontSize(13))
		})
		b.OnClick(func() {
			profile := route{page: pageUser, ref: ref}
			if n := len(a.history); n > 0 && a.history[n-1] == profile {
				a.back()
			} else {
				a.open(profile)
			}
		})
	})
	ui.Text(title).Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3), s.Margin(24, 0, 12, 0))
	list := d.lists[kind]
	if list == nil {
		a.empty("暂时无法查看" + title)
		return
	}
	when(func() bool { return list.private || list.signIn }, func() {
		if list.signIn {
			a.empty("登录后才能查看" + title)
			ui.Button("登录").Style(s.AlignSelf(s.Center)).OnClick(func() { a.openLoginFor(ref.Source) })
		} else {
			a.empty("该用户未公开" + title)
		}
	}, func() {
		when(func() bool { return !list.page.loaded && list.page.loading }, func() {
			m := a.pageShimmer()
			for range 5 {
				ui.Row().Style(s.Padding(10, 12), s.Gap(14), s.Align(s.Center)).Children(func() {
					m.bone(999).Style(square(48))
					ui.Column().Style(s.Gap(4)).Children(func() {
						m.text(14, 1.3).Style(s.Width(96))
						m.text(12.5, 1.3).Style(s.Width(180))
					})
				})
			}
		}, func() {
			a.loadedIn(ui.Column(), 0).Children(func() {
				ui.For(now(func() []music.User { return list.users }), func(u music.User) string { return u.ID }, func(u music.User) {
					a.userTile(music.Ref{Source: ref.Source, ID: u.ID}, u)
				})
				when(func() bool { return list.page.loaded && len(list.users) == 0 }, func() { a.empty(empty) })
				a.pageFoot(func() *paged { return &list.page }, func() { a.moreConnections(r, list) })
			})
		})
	})
}
