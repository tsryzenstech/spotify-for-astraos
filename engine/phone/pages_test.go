package main

import (
	"encoding/json"
	"testing"
)

const homeSaid = `{"home":{"greeting":{"transformedLabel":"Good evening"},"homeChips":[{"id":"music-chip","label":{"transformedLabel":"Music"}}],"sectionContainer":{"sections":{"items":[
{"data":{"__typename":"HomeShortsSectionData"},"sectionItems":{"items":[
 {"uri":"spotify:playlist:0000000000000000000001","content":{"__typename":"PlaylistResponseWrapper","data":{"__typename":"Playlist","uri":"spotify:playlist:0000000000000000000001","name":"Daily Mix 1","description":"With <a href=\"x\">Anna</a> &amp; more","images":{"items":[{"sources":[{"url":"https://i/1","width":null}]}]},"ownerV2":{"data":{"name":"Spotify"}}}}},
 {"uri":"spotify:user:me:collection","content":{"data":{"__typename":"PseudoPlaylist","uri":"spotify:user:me:collection","name":"Liked Songs","image":{"sources":[{"url":"https://i/l"}]}}}},
 {"uri":"spotify:odd:thing","content":{"data":{"name":"?"}}}]}},
{"data":{"__typename":"HomeGenericSectionData","title":{"transformedLabel":"New for you"}},"sectionItems":{"items":[
 {"uri":"spotify:album:0000000000000000000002","content":{"data":{"uri":"spotify:album:0000000000000000000002","name":"Stones","albumType":"ALBUM","artists":{"items":[{"uri":"spotify:artist:0000000000000000000003","profile":{"name":"The Kilns"}}]},"coverArt":{"sources":[{"url":"s","width":64},{"url":"m","width":300},{"url":"l","width":640}]}}}}]}}]}}}}`

func TestThings(t *testing.T) {
	var v any
	if err := json.Unmarshal([]byte(homeSaid), &v); err != nil {
		t.Fatal(err)
	}
	s := list(v, "home.sectionContainer.sections.items")
	quick, shelf := things(list(s[0], "sectionItems.items")), things(list(s[1], "sectionItems.items"))
	if len(quick) != 2 || len(shelf) != 1 {
		t.Fatalf("%d quick, %d on the shelf", len(quick), len(shelf))
	}
	if o := quick[0].(obj); o["name"] != "Daily Mix 1" || o["sub"] != "With Anna & more" || o["pic"] != "https://i/1" {
		t.Errorf("playlist: %v", o)
	}
	if o := quick[1].(obj); o["uri"] != "spotify:collection:tracks" {
		t.Errorf("liked songs: %v", o)
	}
	if o := shelf[0].(obj); o["pic"] != "m" || o["sub"] != "The Kilns" {
		t.Errorf("album: %v", o)
	}
}

func TestColour(t *testing.T) {
	h, l, s := toHls(0.2, 0.5, 0.3)
	if r, g, b := fromHls(h, l, s); abs(r-0.2)+abs(g-0.5)+abs(b-0.3) > 1e-9 {
		t.Errorf("%v %v %v", r, g, b)
	}
}
func abs(x float64) float64 { return max(x, -x) }
