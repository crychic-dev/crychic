// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/application/composer"
	"pingwink/internal/application/session"
	"pingwink/internal/ui/features/chat/compose"
)

func (v *visit) editor(a Account, tasks *session.Session, active *core.Signal[*visit], owner *core.Scope, modal func() bool) compose.Editor {
	drafts, t := tasks.Drafts(), v.target
	live := func() bool { return active.Get() == v && a.Available() && v.reader.Current() }
	canSend := func() bool {
		v.update.Get()
		// Until the command parser accepts a command it cannot go out as chat text.
		return !modal() && live() && drafts.CanSend(t) && !strings.HasPrefix(drafts.Draft(t).Text, "/")
	}
	return compose.Editor{
		Draft: func() composer.Draft { v.update.Get(); return drafts.Draft(t) },
		Edit: func(d composer.Draft) {
			if !live() {
				return
			}
			v.reader.Editing()
			drafts.EditDraft(t, d)
			v.changed()
		},
		Select: func(anchor, caret int) {
			if !live() {
				return
			}
			d := drafts.Draft(t)
			if d.Anchor == anchor && d.Caret == caret {
				return
			}
			drafts.Select(t, anchor, caret)
			v.changed()
		},
		Composition: func(b bool) {
			if !live() {
				return
			}
			drafts.Composition(t, b)
			v.changed()
		},
		CanSend: canSend,
		Sending: func() bool { v.update.Get(); return drafts.Sending(t) },
		Failed:  func() bool { v.update.Get(); return drafts.Failed(t) },
		Send: func(formatted bool) {
			if !canSend() {
				return
			}
			sub, d := drafts.BeginSend(t)
			if sub == nil {
				return
			}
			view, stream := v.reader.View(), v.reader.Snapshot().Stream
			deliver := sub.Bind(func() composer.Delivery { return a.Deliver(view, d, formatted) })
			v.changed()
			go func() {
				err := deliver(tasks.Context(), view, stream)
				owner.Post(func() {
					if tasks.Context().Err() == nil && sub.Finish(err) {
						v.changed()
					}
				})
			}()
		},
	}
}
