// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseMatrixLink(t *testing.T) {
	cases := []struct {
		url  string
		want MatrixLink
		ok   bool
	}{
		{"https://matrix.to/#/@alice:example.org", MatrixLink{User: "@alice:example.org"}, true},
		{"https://matrix.to/#/%40bob_1:example.org?via=example.org", MatrixLink{User: "@bob_1:example.org", Via: []string{"example.org"}}, true},
		{"matrix:u/carol:example.org", MatrixLink{User: "@carol:example.org"}, true},
		{"https://matrix.to/#/#general:example.org", MatrixLink{Room: "#general:example.org"}, true},
		{"https://matrix.to/#/%23my_space%3Afoo.bar?via=foo.bar", MatrixLink{Room: "#my_space:foo.bar", Via: []string{"foo.bar"}}, true},
		{"https://matrix.to/#/!room123:example.org", MatrixLink{Room: "!room123:example.org"}, true},
		{"https://matrix.to/#/%21room123%3Aexample.org?via=example.org", MatrixLink{Room: "!room123:example.org", Via: []string{"example.org"}}, true},
		{"https://link.sable.moe/#/%23features%3Asable.moe", MatrixLink{Room: "#features:sable.moe"}, true},
		{"matrix:r/nixos:nixos.org", MatrixLink{Room: "#nixos:nixos.org"}, true},
		{"matrix:roomid/abc123:example.org", MatrixLink{Room: "!abc123:example.org"}, true},
		// Room v12 IDs have no server part.
		{
			"matrix:roomid/slYdfZRZ_R-1dzELMhnXmCnawnjMs0Me9WpYl7HK7Zs/e/f16KMWXhyCskUOIapk5z3M5LiZ0YevGPE0k3ZBnvD_Q?via=unredacted.org&via=mat.stelpolva.moe",
			MatrixLink{Room: "!slYdfZRZ_R-1dzELMhnXmCnawnjMs0Me9WpYl7HK7Zs", Event: "$f16KMWXhyCskUOIapk5z3M5LiZ0YevGPE0k3ZBnvD_Q", Via: []string{"unredacted.org", "mat.stelpolva.moe"}},
			true,
		},
		{"https://matrix.to/#/!room123:example.org/$event1?via=example.org", MatrixLink{Room: "!room123:example.org", Event: "$event1", Via: []string{"example.org"}}, true},
		{"https://link.sable.moe/#/!room:example.org/$event", MatrixLink{Room: "!room:example.org", Event: "$event"}, true},
		{"matrix:r/nixos:nixos.org/e/event1", MatrixLink{Room: "#nixos:nixos.org", Event: "$event1"}, true},
		{"matrix:u/alice:example.org/e/event1", MatrixLink{}, false},
		{"matrix:roomid/abc:example.org/x/event1", MatrixLink{}, false},
		{"https://matrix.to/#/@alice:example.org/$event1", MatrixLink{}, false},
		{"https://matrix.to/#/#nohost", MatrixLink{}, false},
		{"https://link.sable.moe.evil/#/!room:example.org", MatrixLink{}, false},
		{"https://evilmatrix.to/#/!room:example.org", MatrixLink{}, false},
		{"https://example.org/#/@alice:example.org", MatrixLink{}, false},
		{"https://example.org/#section:1", MatrixLink{}, false},
	}
	for _, tc := range cases {
		got, ok := ParseMatrixLink(tc.url)
		if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseMatrixLink(%q) = (%+v, %v), want (%+v, %v)", tc.url, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSplitBareMatrixRefsURIs(t *testing.T) {
	segs := SplitMessageLinks("See matrix:r/nixos-zhcn:nichi.co, (matrix:u/alice:example.org) and matrix:roomid/abc:example.org?via=example.org. Jump matrix:roomid/abc:example.org/e/evt. Not matrix:roomid/abc:example.org/x/evt or xmatrix:r/x:y")
	var got []string
	var text strings.Builder
	for _, s := range segs {
		text.WriteString(s.Text)
		switch {
		case s.User != "":
			got = append(got, "user "+string(s.User)+" "+s.Text)
		case s.Event != "":
			got = append(got, "event "+s.Room+" "+string(s.Event)+" "+s.Text)
		case s.Room != "":
			got = append(got, "room "+s.Room+" "+s.Text)
		}
	}
	want := []string{
		"room #nixos-zhcn:nichi.co matrix:r/nixos-zhcn:nichi.co",
		"user @alice:example.org matrix:u/alice:example.org",
		"room !abc:example.org matrix:roomid/abc:example.org?via=example.org",
		"event !abc:example.org $evt matrix:roomid/abc:example.org/e/evt",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("unexpected matrix refs:\n got %q\nwant %q", got, want)
	}
	if !strings.HasSuffix(text.String(), "Not matrix:roomid/abc:example.org/x/evt or xmatrix:r/x:y") {
		t.Fatalf("invalid URIs must stay plain text, got %q", text.String())
	}
}

func TestBareRoomAliases(t *testing.T) {
	segs := SplitMessageLinks("Join #general_chat:foo.bar, or (#space:example.org)!")
	var aliases []string
	for _, s := range segs {
		if s.Room != "" {
			aliases = append(aliases, s.Room)
		}
	}
	if len(aliases) != 2 || aliases[0] != "#general_chat:foo.bar" || aliases[1] != "#space:example.org" {
		t.Fatalf("unexpected bare room aliases: %+v (segs=%+v)", aliases, segs)
	}
}

func TestPermalinkComponents(t *testing.T) {
	for _, raw := range []string{
		"https://matrix.to/#/%21room%3Atest/%24one%2Ftwo%3Fthree?via=a.test&via=b.test",
		"matrix://example.org/roomid/room:test/event/one%2Ftwo%3Fthree?via=a.test&via=b.test",
		"matrix:roomid/room:test/e/one%2Ftwo%3Fthree?via=a.test&via=b.test",
	} {
		got, ok := ParseMatrixLink(raw)
		if !ok || got.Room != "!room:test" || got.Event != "$one/two?three" || strings.Join(got.Via, ",") != "a.test,b.test" || IsWebLink(raw) {
			t.Errorf("%q: %+v", raw, got)
		}
	}
	for _, raw := range []string{
		"https://matrix.to/#/!abc/", "https://MATRIX.TO./#/not-an-id", "https://link.sable.moe/other#/@alice:test",
		"https://matrix.to/#/!abc/$one/two", "https://matrix.to/#/!abc/%24one%0Atwo",
		"https://matrix.to/#/%2540alice:test", "matrix:r/alias:test/e/", "matrix:roomid/abc/e/%E2%80%AE",
		"matrix:u/abc:test?via=not%20a%20server", "https://a@matrix.to/#/!room", "https://a@example.org", "https://:80",
		"matrix:roomid/a:test?via=a.test&via=%GG", "matrix:roomid/a:test?via=a.test&via=b.test;x=y",
		"https://...", "https://example.org:", "https://example.org:0", "https://example.org:65536", "https://example.org/?q=%QQ",
		"https://example.org/\u202e", "https://example.org/a b", "//example.org", "file:///tmp/test", "https:example.org",
	} {
		if _, ok := ParseMatrixLink(raw); ok || IsWebLink(raw) {
			t.Errorf("unexpected destination %q", raw)
		}
	}
}

func TestMessageLinkBoundaries(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{"see https://example.org/docs.", "https://example.org/docs"},
		{"see https://example.org/a?x=(1)&y=2, ok", "https://example.org/a?x=(1)&y=2"},
		{"(https://example.org/a_(b))", "https://example.org/a_(b)"},
		{"mail a@example.org, not a link", ""},
		{"#" + strings.Repeat("a", 250) + ":test", ""},
		{"#" + strings.Repeat("a", 249) + ":test", "#" + strings.Repeat("a", 249) + ":test"},
		{"https://example.org/a and http://example.org/b!", "https://example.org/a http://example.org/b"},
		{"xhttps://example.org HTTPs://valid.test/#alias:test", "HTTPs://valid.test/#alias:test"},
		{"#one:test, 美咲 (matrix:u/alice:test) https://matrix.to/#/!room/$evt.", "#one:test @alice:test !room$evt"},
		{"https://matrix.to/#/nope or matrix:fake/https://example.org", ""},
		{"https://evilmatrix.to/#/!abc:test", "https://evilmatrix.to/#/!abc:test"},
	} {
		var got []string
		var full strings.Builder
		for _, s := range SplitMessageLinks(tt.body) {
			full.WriteString(s.Text)
			switch {
			case s.Web:
				got = append(got, s.Text)
			case s.Room != "":
				got = append(got, s.Room+string(s.Event))
			case s.User != "":
				got = append(got, string(s.User))
			}
		}
		if full.String() != tt.body || strings.Join(got, " ") != tt.want {
			t.Errorf("%q: reconstructed %q with %q, want %q", tt.body, full.String(), got, tt.want)
		}
	}
}
