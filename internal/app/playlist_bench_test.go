package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// BenchmarkLongPlaylist separates the source's work (including the simulated
// round trips) from the first frame showing its songs. Set CLOUDY_DEV_NETEASE_PLUGIN
// to a built plugin directory to compare it with the bundled version.
func BenchmarkLongPlaylist(b *testing.B) {
	dir := os.Getenv("CLOUDY_DEV_NETEASE_PLUGIN")
	if dir == "" {
		root := b.TempDir()
		if err := bundledNetEase.Settle(root, true); err != nil {
			b.Fatal(err)
		}
		dir = filepath.Join(root, music.NetEase)
	}
	const n = 5000
	replies := playlistReplies(b, n)
	old := http.DefaultTransport
	http.DefaultTransport = replies
	b.Cleanup(func() { http.DefaultTransport = old })
	p, err := plugin.Load(dir, b.TempDir(), plugin.Host{Secrets: pluginSecrets{testPluginSecrets{}}})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(p.Close)
	// The plugin is already running by the time the sidebar shows saved playlists.
	if _, err := p.Playlist(b.Context(), "9"); err != nil {
		b.Fatal(err)
	}
	for _, delay := range []time.Duration{0, 80 * time.Millisecond} {
		b.Run(delay.String(), func(b *testing.B) {
			replies.delay = delay
			var source, frame time.Duration
			var requests int
			for b.Loop() {
				b.StopTimer()
				a := newTestApp()
				a.settings = defaultSettings()
				a.profile = &music.Account{ID: "1"}
				a.saved = []music.Playlist{{ID: "9", Name: "收藏", TrackCount: n}}
				a.route = route{page: pagePlaylist, ref: neteaseRef(9)}
				a.loadingPl[a.route.ref] = true
				tt := ui.NewTester(a.view, 1200, 800)
				settle(tt)
				b.StartTimer()
				start := time.Now()
				pl, err := p.Playlist(b.Context(), "9")
				if err != nil {
					b.Fatal(err)
				}
				received := time.Now()
				a.playlistAnswered(a.accountGen, a.route.ref, pl, nil)
				a.redraw()
				tt.Frame()
				source += received.Sub(start)
				frame += time.Since(received)
				b.StopTimer()
				if len(a.trackRow) != n || pl.Tracks[0].ID != "9007199254740993" {
					b.Fatalf("wrong playlist: %d rows", len(a.trackRow))
				}
				requests += 1 + int(replies.batch.Load())
				tt.Close()
				b.StartTimer()
			}
			b.ReportMetric(source.Seconds()*1000/float64(b.N), "ms/source")
			b.ReportMetric(frame.Seconds()*1000/float64(b.N), "ms/frame")
			b.ReportMetric(float64(requests)/float64(b.N), "requests/op")
		})
	}
}

// The initial response has all the songs, with a separate privilege for
// each. Replay the same volume of metadata in the subsequent detail calls.
type playlistTransport struct {
	playlist []byte
	details  [][]byte
	batch    atomic.Int32
	delay    time.Duration
}

func playlistReplies(b *testing.B, n int) *playlistTransport {
	type object = map[string]any
	marshal := func(v object) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			b.Fatal(err)
		}
		return data
	}
	var ids, songs, privileges []object
	for i := range n {
		id := int64(9007199254740993) + int64(i)
		ids = append(ids, object{"id": id, "at": 1728123456612, "uid": 111222333})
		songs = append(songs, object{
			"id": id, "name": fmt.Sprintf("歌曲 %d", i), "dt": 235000, "fee": 1, "mark": 1048576,
			"ar": []object{{"id": 234243, "name": "歌手"}},
			"al": object{"id": 444009, "name": "专辑", "pic": int64(109951165817900107)},
			"h":  object{"br": 320000, "size": 7800030}, "l": object{"br": 128000, "size": 3120020},
		})
		privileges = append(privileges, object{"id": id, "st": 0, "pl": 320000, "fee": 1, "cs": false})
	}
	r := &playlistTransport{playlist: marshal(object{"code": 200, "privileges": privileges, "playlist": object{
		"id": 9, "name": "收藏", "subscribed": true, "trackCount": n, "trackIds": ids, "tracks": songs,
	}})}
	for i := 0; i < n; i += 400 {
		end := min(i+400, n)
		r.details = append(r.details, marshal(object{"code": 200, "songs": songs[i:end], "privileges": privileges[i:end]}))
	}
	return r
}

func (r *playlistTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	switch req.URL.Path {
	case "/api/v6/playlist/detail":
		r.batch.Store(0)
		body = r.playlist
	case "/eapi/v3/song/detail":
		i := int(r.batch.Add(1)) - 1
		if i >= len(r.details) {
			return nil, fmt.Errorf("unexpected detail batch %d", i)
		}
		body = r.details[i]
	default:
		return nil, fmt.Errorf("unexpected request to %s", req.URL.Path)
	}
	time.Sleep(r.delay)
	return &http.Response{Request: req, StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}, nil
}
