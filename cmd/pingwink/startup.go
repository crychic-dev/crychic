// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/rs/zerolog"

	"pingwink/internal/cache"
	"pingwink/internal/config"
	"pingwink/internal/matrix"
	"pingwink/internal/state"
	"pingwink/internal/ui/app"
	"pingwink/internal/uiprof"
)

// The window starts one attempt at a time. Ownership passes to the command
// even if the graph exits while the ready notification is in flight.
type startup struct {
	dirs    config.Dirs
	log     zerolog.Logger
	prefs   *config.PrefsStore
	trace   *uiprof.Recorder
	jobs    sync.WaitGroup
	cache   *cache.Store
	service *matrix.Service
	cancel  context.CancelFunc
}

func (s *startup) open(parent context.Context, notify func(), ready func(*app.Connection)) {
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.jobs.Go(func() {
		conn, err := s.load(ctx, notify)
		if err != nil {
			s.release()
			cancel()
			if parent.Err() == nil {
				s.log.Error().Err(err).Msg("Could not open local session")
				ready(nil)
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		ready(conn)
		if ctx.Err() != nil {
			return
		}
		s.trace.Record(uiprof.ActorUI, "startup.matrix_sync_start", "", nil)
		if err := s.service.Start(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn().Err(err).Msg("Matrix startup warning")
		}
	})
}

func (s *startup) load(ctx context.Context, notify func()) (*app.Connection, error) {
	p := s.prefs.Get()
	c, err := cache.Open(filepath.Join(s.dirs.Cache, "cache.db"), int64(p.MediaCacheMB)<<20)
	if err != nil {
		return nil, err
	}
	s.cache = c
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	store := state.NewStore()
	svc, err := matrix.NewService(s.dirs, s.log, store, c, notify)
	if err != nil {
		return nil, err
	}
	s.service = svc
	svc.SetPrefsStore(s.prefs)
	if err := svc.LoadLocal(ctx); err != nil {
		return nil, err
	}
	s.trace.Record(uiprof.ActorUI, "startup.local_db_loaded", "", nil)
	return &app.Connection{Service: svc, Store: store}, nil
}

func (s *startup) close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.jobs.Wait()
	s.release()
}

func (s *startup) release() {
	if s.service != nil {
		s.service.Stop()
		s.service = nil
	}
	if s.cache != nil {
		_ = s.cache.Close()
		s.cache = nil
	}
}
