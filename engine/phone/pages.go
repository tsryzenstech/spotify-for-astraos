// The pages that go-librespot has no interface for, asked the way Spotify's own web page asks them, and made small: every
// thing in them becomes {uri, name, pic, sub, …}. What is not understood is left out, never guessed.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The questions are kept at Spotify under a sum. These are the ones its page used when this was made; when one is not
// known there any more, the page says the new one.
var sums = map[string]string{
	"home":                "b15801631eddd11480e2ffff75f2e7e68678c3f2fa4e9893829ee6b7dff1ff0b",
	"queryArtistOverview": "eafb1620d783ece118e72fbfede2b0064483e029d3c1aafafa1c2de0e25a89e7",
	"getAlbum":            "0b6ce3511e1b02e4a40fa95440f992acbe85080eb308af9194322d708fc1914f",
	"fetchPlaylist":       "5c94045b048151be305a86df3e5c339309cbe07082e2f7975dbf14b055b06e6b",
	"queryWhatsNewFeed":   "d889c8c936ab192af8ced595427f5ba2acdf63478fdc0a181c8d477f8322630e",
}
var sumsLock sync.Mutex
var sumsAt time.Time

var bundle = regexp.MustCompile(`https://open\.spotifycdn\.com/cdn/build/web-player/web-player\.[0-9a-f]+\.js`)
var asked = regexp.MustCompile(`"(\w+)","(?:query|mutation)","([0-9a-f]{64})"`)

func sumsFile() string { return filepath.Join(home, "sums.json") }

// learn reads the sums out of Spotify's page, at most once an hour.
func learn() bool {
	sumsLock.Lock()
	defer sumsLock.Unlock()
	if time.Since(sumsAt) < time.Hour {
		return false
	}
	sumsAt = time.Now()
	b, _, err := fetch("https://open.spotify.com/", 4<<20)
	if err != nil {
		return false
	}
	u := bundle.Find(b)
	if u == nil {
		return false
	}
	if b, _, err = fetch(string(u), 32<<20); err != nil {
		return false
	}
	n := 0
	for _, m := range asked.FindAllSubmatch(b, -1) {
		if _, ok := sums[string(m[1])]; ok {
			sums[string(m[1])] = string(m[2])
			n++
		}
	}
	if j, err := json.Marshal(sums); err == nil && n > 0 {
		_ = os.WriteFile(sumsFile(), j, 0o600)
	}
	return n > 0
}

var sumsOnce sync.Once

func query(name string, vars obj) (obj, error) {
	sumsOnce.Do(func() {
		if b, err := os.ReadFile(sumsFile()); err == nil {
			had := map[string]string{}
			if json.Unmarshal(b, &had) == nil {
				sumsLock.Lock()
				for k, v := range had {
					sums[k] = v
				}
				sumsLock.Unlock()
			}
		}
	})
	for again := false; ; again = true {
		sumsLock.Lock()
		h := sums[name]
		sumsLock.Unlock()
		v, err := p.ask("POST", "/astra/query", nil, obj{"name": name, "hash": h, "vars": vars})
		if err != nil {
			if !again && strings.HasPrefix(err.Error(), "412") && learn() {
				continue
			}
			return nil, err
		}
		o, _ := v.(obj)
		if o == nil {
			return nil, errors.New("Spotify did not answer")
		}
		return o, nil
	}
}

// at goes down into what came, by names with a point between them.
func at(v any, way string) any {
	for _, k := range strings.Split(way, ".") {
		o, ok := v.(obj)
		if !ok {
			return nil
		}
		v = o[k]
	}
	return v
}
func str(v any, ways ...string) string {
	for _, w := range ways {
		if s, ok := at(v, w).(string); ok && s != "" {
			return s
		}
	}
	return ""
}
func num(v any, ways ...string) float64 {
	for _, w := range ways {
		if n, ok := at(v, w).(float64); ok {
			return n
		}
	}
	return 0
}
func list(v any, ways ...string) []any {
	for _, w := range ways {
		if l, ok := at(v, w).([]any); ok {
			return l
		}
	}
	return nil
}

// pic is a picture at least 300 wide, if there is one.
func pic(v any, ways ...string) string {
	for _, w := range ways {
		best, wide := "", -1.0
		for _, s := range list(v, w) {
			n := num(s, "width", "maxWidth")
			if u := str(s, "url"); u != "" && (best == "" || wide < 300 && n > wide || n >= 300 && n < wide) {
				best, wide = u, n
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

func names(l []any) (n []string, u []string) {
	n, u = []string{}, []string{}
	for _, a := range l {
		if s := str(a, "profile.name", "name", "data.profile.name"); s != "" {
			n = append(n, s)
			u = append(u, str(a, "uri", "data.uri"))
		}
	}
	return n, u
}

// thing is one album, playlist, artist, show, episode or song, as the app draws it; nil when it is none of them.
func thing(x any) obj {
	d := x
	for _, k := range []string{"content", "itemV2", "item", "entity", "data"} {
		for i := 0; i < 2; i++ {
			if y, ok := at(d, k).(obj); ok {
				d = y
			}
		}
	}
	u := str(d, "uri", "_uri")
	if u == "" {
		u = str(x, "uri", "content.uri", "_uri")
	}
	k := strings.Split(u, ":")
	if len(k) < 3 {
		return nil
	}
	o := obj{"uri": u, "name": str(d, "name", "profile.name", "title"), "sub": ""}
	switch k[1] {
	case "playlist":
		o["pic"] = pic(d, "images.sources", "coverArt.sources")
		if l := list(d, "images.items"); o["pic"] == "" && len(l) > 0 {
			o["pic"] = pic(l[0], "sources")
		}
		o["by"] = str(d, "ownerV2.data.name", "owner.name")
		if o["sub"] = plain(str(d, "description")); o["sub"] == "" {
			o["sub"] = o["by"]
		}
	case "album":
		o["pic"] = pic(d, "coverArt.sources")
		n, l := names(list(d, "artists.items"))
		o["artist_names"], o["artist_uris"], o["sub"] = n, l, strings.Join(n, ", ")
		o["type"] = strings.ToLower(str(d, "type", "albumType"))
		if y := num(d, "date.year"); y > 0 {
			o["year"] = y
		} else if s := str(d, "date.isoString", "releaseDate.isoString"); len(s) >= 4 {
			o["year"] = json.Number(s[:4])
		}
	case "artist":
		o["pic"] = pic(d, "visuals.avatarImage.sources", "images.sources")
	case "show":
		o["pic"], o["sub"] = pic(d, "coverArt.sources"), str(d, "publisher.name")
	case "episode":
		o["pic"], o["sub"] = pic(d, "coverArt.sources", "podcastV2.data.coverArt.sources"), str(d, "podcastV2.data.name")
		o["duration"] = num(d, "duration.totalMilliseconds")
	case "track":
		n, l := names(list(d, "artists.items", "firstArtist.items"))
		o["artist_names"], o["artist_uris"], o["sub"] = n, l, strings.Join(n, ", ")
		o["album_uri"], o["album_name"] = str(d, "albumOfTrack.uri"), str(d, "albumOfTrack.name")
		o["pic"] = pic(d, "albumOfTrack.coverArt.sources", "album.coverArt.sources")
		o["album_cover_url"] = o["pic"]
		o["duration"] = num(d, "duration.totalMilliseconds", "trackDuration.totalMilliseconds")
		o["explicit"] = str(d, "contentRating.label") == "EXPLICIT"
		if s := str(d, "playcount"); s != "" {
			o["heard"] = s
		}
	case "user", "collection":
		o["pic"] = pic(d, "images.sources", "image.sources")
		if k[1] == "user" && !strings.HasSuffix(u, ":collection") {
			return nil
		}
		o["uri"] = "spotify:collection:tracks"
	default:
		return nil
	}
	if o["name"] == "" {
		return nil
	}
	return o
}

func things(l []any) []any {
	r := []any{}
	had := map[string]bool{}
	for _, x := range l {
		if o := thing(x); o != nil && !had[o["uri"].(string)] {
			had[o["uri"].(string)] = true
			r = append(r, o)
		}
	}
	return r
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(s string) string {
	s = tags.ReplaceAllString(s, "")
	for _, x := range [][2]string{{"&amp;", "&"}, {"&#x27;", "'"}, {"&#39;", "'"}, {"&quot;", "\""}, {"&lt;", "<"}, {"&gt;", ">"}, {"&#x2F;", "/"}} {
		s = strings.ReplaceAll(s, x[0], x[1])
	}
	return strings.TrimSpace(s)
}

// first is the first page: the quick ones at the top, and the shelves.
func first(zone, facet string) (any, error) {
	if zone == "" {
		zone = "UTC"
	}
	v, err := query("home", obj{"homeEndUserIntegration": "INTEGRATION_WEB_PLAYER", "timeZone": zone, "sp_t": "", "facet": facet, "sectionItemsLimit": 12, "includeEpisodeContentRatingsV2": false, "includeHomeChapterVideoCards": false})
	if err != nil {
		return nil, err
	}
	quick, shelves := []any{}, []any{}
	for _, s := range list(v, "home.sectionContainer.sections.items") {
		l := things(list(s, "sectionItems.items"))
		if len(l) == 0 {
			continue
		}
		t := str(s, "data.title.transformedLabel", "data.title.text", "data.headerEntity.data.name")
		if k := str(s, "data.__typename"); strings.Contains(k, "Shorts") {
			quick = append(quick, l...)
		} else {
			shelves = append(shelves, obj{"name": t, "sub": str(s, "data.subtitle.transformedLabel", "data.subtitle.text"), "items": l, "lately": strings.Contains(k, "RecentlyPlayed")})
		}
	}
	chips := []any{}
	for _, c := range list(v, "home.homeChips") {
		if id := str(c, "id"); id != "" {
			chips = append(chips, []any{id, str(c, "label.transformedLabel", "label.text", "name")})
		}
	}
	return obj{"hello": str(v, "home.greeting.transformedLabel", "home.greeting.text"), "quick": quick, "shelves": shelves, "chips": chips}, nil
}

func releases(l []any) []any {
	r := []any{}
	for _, x := range l {
		if i := list(x, "releases.items"); len(i) > 0 {
			x = i[0]
		}
		r = append(r, x)
	}
	return things(r)
}

func artist(uri string) (any, error) {
	v, err := query("queryArtistOverview", obj{"uri": uri, "locale": "", "preReleaseV2": false, "includeMusicVideoPreviews": false})
	if err != nil {
		return nil, err
	}
	a := at(v, "artistUnion")
	if str(a, "profile.name") == "" {
		return nil, errors.New("404")
	}
	top := []any{}
	for _, t := range list(a, "discography.topTracks.items") {
		if o := thing(at(t, "track")); o != nil {
			top = append(top, o)
		}
	}
	places := []any{}
	for _, c := range list(a, "stats.topCities.items") {
		places = append(places, []any{str(c, "city"), num(c, "numberOfListeners")})
	}
	return obj{"uri": uri, "name": str(a, "profile.name"), "sure": at(a, "profile.verified") == true || at(a, "onPlatformReputationTrait.verification.isVerified") == true,
		"pic": pic(a, "visuals.avatarImage.sources"), "wide": pic(a, "headerImage.data.sources", "visuals.headerImage.sources"), "about": plain(str(a, "profile.biography.text")),
		"monthly": num(a, "stats.monthlyListeners"), "followers": num(a, "stats.followers"), "rank": num(a, "stats.worldRank"), "places": places, "top": top,
		"popular": releases(list(a, "discography.popularReleasesAlbums.items")), "albums": releases(list(a, "discography.albums.items")), "singles": releases(list(a, "discography.singles.items")),
		"latest": thing(at(a, "discography.latest")), "like": things(list(a, "relatedContent.relatedArtists.items")), "with": things(list(a, "relatedContent.featuringV2.items")), "found": things(list(a, "relatedContent.discoveredOnV2.items"))}, nil
}

func album(uri string) (any, error) {
	v, err := query("getAlbum", obj{"uri": uri, "locale": "", "offset": 0, "limit": 50})
	if err != nil {
		return nil, err
	}
	a := at(v, "albumUnion")
	n, u := names(list(a, "artists.items"))
	who := ""
	if l := list(a, "artists.items"); len(l) > 0 {
		who = pic(l[0], "visuals.avatarImage.sources")
	}
	rights := []any{}
	for _, c := range list(a, "copyright.items") {
		rights = append(rights, strings.TrimSpace(map[string]string{"C": "© ", "P": "℗ "}[str(c, "type")]+str(c, "text")))
	}
	more := []any{}
	for _, x := range list(a, "moreAlbumsByArtist.items") {
		more = append(more, releases(list(x, "discography.popularReleasesAlbums.items"))...)
	}
	return obj{"uri": uri, "name": str(a, "name"), "type": strings.ToLower(str(a, "type")), "date": str(a, "date.isoString"), "label": str(a, "label"), "rights": rights,
		"pic": pic(a, "coverArt.sources"), "artist_names": n, "artist_uris": u, "face": who, "more": more, "count": num(a, "tracksV2.totalCount")}, nil
}

func playlist(uri string) (any, error) {
	v, err := query("fetchPlaylist", obj{"uri": uri, "offset": 0, "limit": 1, "enableWatchFeedEntrypoint": false, "includeEpisodeContentRatingsV2": false})
	if err != nil {
		return nil, err
	}
	a := at(v, "playlistV2")
	o := thing(a)
	if o == nil {
		return nil, errors.New("404")
	}
	o["sub"], o["likes"], o["count"] = plain(str(a, "description")), num(a, "followers"), num(a, "content.totalCount")
	o["byUri"], o["byPic"] = str(a, "ownerV2.data.uri"), pic(a, "ownerV2.data.avatar.sources")
	return o, nil
}

func news() (any, error) {
	v, err := query("queryWhatsNewFeed", obj{"offset": 0, "limit": 50, "onlyUnPlayedItems": false, "includedContentTypes": []any{}, "includeEpisodeContentRatingsV2": false})
	if err != nil {
		return nil, err
	}
	return things(list(v, "whatsNewFeedItems.items")), nil
}

// words are the words of a song, each line with its time when they have one.
func words(uri string) (any, error) {
	k := strings.Split(uri, ":")
	if len(k) != 3 || k[1] != "track" || !isId.MatchString(k[2]) {
		return nil, nil
	}
	v, err := p.ask("GET", "/astra/words/"+k[2], nil, nil)
	if err != nil || v == nil {
		return nil, err
	}
	l := []any{}
	for _, x := range list(v, "lyrics.lines") {
		var ms float64
		if s := str(x, "startTimeMs"); s != "" {
			_ = json.Unmarshal([]byte(s), &ms)
		}
		l = append(l, []any{ms / 1000, str(x, "words")})
	}
	if len(l) == 0 {
		return nil, nil
	}
	return obj{"timed": str(v, "lyrics.syncType") == "LINE_SYNCED", "by": str(v, "lyrics.providerDisplayName"), "lines": l}, nil
}
