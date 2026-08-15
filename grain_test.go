package main

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"
)

func TestValidatePathArg(t *testing.T) {
	bad := []string{"", "../etc", "a/b", "a%2e", "a\x00b", "a\\b", "..", "%2e%2e"}
	for _, v := range bad {
		if validatePathArg("id", v) == nil {
			t.Errorf("expected %q to be rejected", v)
		}
	}
	good := []string{"rec_123", "abc-DEF_9", "uuid-like-4f3a"}
	for _, v := range good {
		if err := validatePathArg("id", v); err != nil {
			t.Errorf("expected %q to pass, got %v", v, err)
		}
	}
}

func TestParseArgsInterleaved(t *testing.T) {
	known := map[string]bool{"fields": true, "page-all": false, "title": true}
	// positional before AND after flags, flag with = form, bool flag.
	flags, pos, err := parseArgs([]string{"REC1", "--fields", "id,name", "--page-all", "--title=Hi", "X"}, known)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pos, []string{"REC1", "X"}) {
		t.Errorf("positionals: %v", pos)
	}
	if flags["fields"] != "id,name" || flags["page-all"] != "true" || flags["title"] != "Hi" {
		t.Errorf("flags: %v", flags)
	}
	if _, _, err := parseArgs([]string{"--nope"}, known); err == nil {
		t.Error("expected unknown flag error")
	}
}

func TestPruneValue(t *testing.T) {
	in := map[string]any{
		"id": "1", "secret": "x",
		"speaker": map[string]any{"name": "A", "email": "a@b"},
		"list":    []any{map[string]any{"id": "2", "drop": true}},
	}
	got := pruneValue(in, parseFields("id,speaker.name,list.id"))
	want := map[string]any{
		"id":      "1",
		"speaker": map[string]any{"name": "A"},
		"list":    []any{map[string]any{"id": "2"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}

func TestBuildURLEscapesAndValidates(t *testing.T) {
	cfg := &Config{BaseURL: "https://api.grain.com"}
	c := &Cmd{Path: "/recordings/{id}/tags/{tag}", Args: []Arg{{"id", true, ""}, {"tag", true, ""}}}
	u, err := buildURL(cfg, c, map[string]string{"id": "rec1", "tag": "hot lead"}, url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	want := "https://api.grain.com/_/public-api/v2/recordings/rec1/tags/hot%20lead"
	if u != want {
		t.Errorf("got %s", u)
	}
	if _, err := buildURL(cfg, c, map[string]string{"id": "../x", "tag": "t"}, url.Values{}); err == nil {
		t.Error("expected traversal rejection")
	}
}

func TestBuildBodyMerges(t *testing.T) {
	b, err := buildBody(`{"a":1,"b":2}`, map[string]any{"b": 9, "c": 3})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	if got["a"].(float64) != 1 || got["b"].(float64) != 9 || got["c"].(float64) != 3 {
		t.Errorf("merge wrong: %v", got)
	}
	if b, _ := buildBody("", nil); b != nil {
		t.Errorf("empty body should be nil, got %s", b)
	}
}
