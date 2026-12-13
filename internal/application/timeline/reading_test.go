// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"testing"
	"time"

	"pingwink/internal/state"
)

func TestReadingContinuity(t *testing.T) {
	for _, mode := range []string{"continue", "jump", "stale", "own", "pending", "synthetic", "earlier"} {
		t.Run(mode, func(t *testing.T) {
			s := fixture("$a", "$b", "$c")
			s.WithLock(func(s *state.Store) {
				s.ReadPositions[room] = state.ReadPosition{EventID: "$b", Timestamp: time.Unix(2, 0), ScrollAnchorID: "$a", ScrollAnchorOffset: -7}
				switch mode {
				case "own":
					s.Timelines[room][2].Sender = s.Account.UserID
				case "pending":
					s.Timelines[room][2].IsPending = true
				case "synthetic":
					s.Timelines[room][2].EventID = "status-group:$c"
				}
			})
			r := open(t, s)
			r.Interrupt()
			if mode == "continue" || mode == "jump" {
				s.WithLock(func(s *state.Store) {
					msgs := events("$x", "$b", "$c")
					if mode == "jump" {
						msgs = events("$x", "$y", "$c")
						msgs[0].Timestamp = time.Unix(3, 0)
						msgs[1].Timestamp = time.Unix(4, 0)
					}
					s.SetFocusedTimelineLocked(room, &state.FocusedTimeline{TargetEventID: "$x", Messages: msgs, StartToken: "before"})
				})
				r.Refresh()
			}
			snap := r.Snapshot()
			p := state.Reading{Anchor: "$a", Offset: 2, Through: "$c", End: true}
			switch mode {
			case "stale":
				replace(s, "$c")
			case "earlier":
				p.Through, p.End = "$a", false
			case "synthetic":
				p.Through = "status-group:$c"
			}
			move, ok := r.Reading(snap, p)
			if mode != "continue" && mode != "earlier" {
				if ok {
					t.Fatal("unauthorized", move)
				}
				return
			}
			if !ok {
				t.Fatal("not authorized")
			}
			s.WithLock(func(st *state.Store) {
				_, advanced, receipt := r.View().ApplyReadingLocked(st, snap, move)
				pos := st.ReadPositions[room]
				if receipt {
					t.Fatal("unexpected receipt")
				}
				if mode == "continue" {
					if !advanced || pos.EventID != "$c" || pos.ScrollAnchorID != "$a" || pos.ScrollAnchorOffset != -7 {
						t.Fatal(pos)
					}
				} else if advanced || pos.EventID != "$b" || pos.ScrollAnchorOffset != 2 {
					t.Fatal(pos)
				}
			})
		})
	}
}
