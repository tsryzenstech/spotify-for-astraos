// What the app for phones asks Spotify's server beyond the interface of go-librespot: the first page, the page of an
// artist, what is kept in the library, the words of a song. Laid into the package daemon (GNU GPL 3).
// It asks with the session of the person who is signed in, as go-librespot does for a search.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/devgianlu/go-librespot/spclient"
)

var astraPlayer atomic.Pointer[AppPlayer]

// astraListen: an address that starts with "unix:" is a socket in a folder only this app can read. On a phone every app
// reaches the ports of the phone itself, and whoever reaches this interface acts for the person.
func astraListen(address, rest string) (net.Listener, error) {
	path, ok := strings.CutPrefix(address, "unix:")
	if !ok {
		return net.Listen("tcp", rest)
	}
	_ = os.Remove(path)
	l, err := net.Listen("unix", path)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	return l, err
}

type astraQuery struct {
	Name string         `json:"name"`
	Hash string         `json:"hash"`
	Vars map[string]any `json:"vars"`
}

func astraAnswer(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		code := http.StatusBadGateway
		var limited *spclient.RateLimitedError
		var query *spclient.PathfinderError
		if errors.As(err, &limited) {
			code = http.StatusTooManyRequests
		} else if errors.As(err, &query) && query.IsQueryHashOutdated() {
			code = http.StatusPreconditionFailed
		}
		http.Error(w, err.Error(), code)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// astraRoutes are three more ways into the daemon.
func astraRoutes(m *http.ServeMux) {
	with := func(f func(ctx context.Context, p *AppPlayer, r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p := astraPlayer.Load()
			if p == nil || p.sess == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
			defer cancel()
			v, err := f(ctx, p, r)
			astraAnswer(w, v, err)
		}
	}
	m.HandleFunc("POST /astra/query", with(func(ctx context.Context, p *AppPlayer, r *http.Request) (any, error) {
		var q astraQuery
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q); err != nil {
			return nil, err
		}
		return p.sess.Spclient().PathfinderQuery(ctx, q.Name, q.Hash, q.Vars)
	}))
	m.HandleFunc("GET /astra/words/{id}", with(func(ctx context.Context, p *AppPlayer, r *http.Request) (any, error) {
		resp, err := p.sess.Spclient().Request(ctx, "GET", "/color-lyrics/v2/track/"+r.PathValue("id"),
			map[string][]string{"format": {"json"}, "vocalRemoval": {"false"}}, http.Header{"Accept": {"application/json"}, "App-Platform": {"WebPlayer"}}, nil)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
			return nil, nil // (this song has no words here)
		} else if resp.StatusCode != http.StatusOK {
			return nil, errors.New("the words: " + resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return nil, err
		}
		return json.RawMessage(b), nil
	}))
	// What is kept: albums and songs are in one set of the collection, artists and shows each in one of their own.
	m.HandleFunc("POST /astra/keep", with(func(ctx context.Context, p *AppPlayer, r *http.Request) (any, error) {
		var q struct {
			Uris []string `json:"uris"`
			Ask  bool     `json:"ask"`
			On   bool     `json:"on"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q); err != nil {
			return nil, err
		}
		sets := map[string][]string{}
		for _, u := range q.Uris {
			set := "collection"
			if k := strings.Split(u, ":"); len(k) < 3 {
				return nil, errors.New("not an address of Spotify")
			} else if k[1] == "artist" || k[1] == "show" {
				set = k[1]
			}
			sets[set] = append(sets[set], u)
		}
		is := map[string]bool{}
		for set, uris := range sets {
			if q.Ask {
				l, err := p.sess.Spclient().CollectionContains(ctx, p.sess.Username(), set, uris)
				if err != nil {
					return nil, err
				}
				for i, u := range uris {
					is[u] = i < len(l) && l[i]
				}
			} else if err := p.sess.Spclient().CollectionWrite(ctx, p.sess.Username(), set, uris, !q.On); err != nil {
				return nil, err
			} else {
				for _, u := range uris {
					is[u] = q.On
				}
			}
		}
		return is, nil
	}))
}
