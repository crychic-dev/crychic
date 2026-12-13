// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/rs/zerolog"

	"pingwink"
	"pingwink/internal/applog"
	"pingwink/internal/config"
	"pingwink/internal/instance"
	"pingwink/internal/profiling"
	"pingwink/internal/ui/app"
	"pingwink/internal/uiprof"
)

func main() {
	logLevelFlag := flag.String("log-level", "", "log level: trace, debug, info, warn or error (or set PINGWINK_LOG_LEVEL)")
	flag.Parse()

	dirs, err := config.ResolveDirs(pingwink.AppID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pingwink: failed to resolve directories: %v\n", err)
		os.Exit(1)
	}

	diagnostic, diagErr := config.TakeDiagnosticLaunch(dirs.Data)

	level, levelErr := zerolog.ParseLevel(strings.ToLower(strings.TrimSpace(cmp.Or(*logLevelFlag, os.Getenv("PINGWINK_LOG_LEVEL"), "info"))))
	if levelErr != nil {
		level = zerolog.InfoLevel
	}
	if diagnostic {
		level = min(level, zerolog.DebugLevel)
	}
	zerolog.TimeFieldFormat = "2006-01-02T15:04:05.000Z07:00"
	logFile := &applog.File{}
	log := zerolog.New(zerolog.MultiLevelWriter(zerolog.ConsoleWriter{Out: os.Stderr}, logFile)).
		With().
		Timestamp().
		Logger().
		Level(level)
	// Fall back to log when callers pass a context without a logger, so
	// hicli and mautrix zerolog.Ctx(ctx) diagnostics are not dropped.
	zerolog.DefaultContextLogger = &log
	applog.RouteStdlib(log)
	if levelErr != nil {
		log.Warn().Err(levelErr).Msg("Ignoring invalid log level")
	}
	if diagErr != nil {
		log.Warn().Err(diagErr).Msg("Failed to read the diagnostic launch request")
	}

	// On Linux and Windows with an app ID, nsgo claims the single-instance lock
	// and hands duplicate launches to the running window inside nsgo.Run.
	// Without an app ID (plain go run/go build) or on macOS direct launches,
	// acquire the data-directory lock before starting the GUI runtime.
	nsgoHandoff := core.App().ID != "" && (runtime.GOOS == "linux" || runtime.GOOS == "windows")

	var dataLock *instance.Lock
	if !nsgoHandoff {
		dataLock, err = instance.Acquire(dirs.Data)
		if errors.Is(err, instance.ErrAlreadyRunning) {
			log.Info().Str("data_dir", dirs.Data).Msg("Another Pingwink instance is already running")
			return
		}
		if err != nil {
			log.Error().Err(err).Msg("Failed to acquire instance lock")
			os.Exit(1)
		}
	}

	prefs := config.LoadPreferences(dirs.Config)
	windowOpts := []nsgo.Option{
		nsgo.InstanceKey(instance.CanonicalDir(dirs.Data)),
		nsgo.WindowFrame(core.WindowFrame{
			X:      core.Points(prefs.WindowX),
			Y:      core.Points(prefs.WindowY),
			Move:   prefs.WindowPlaced,
			Width:  core.Points(prefs.WindowWidth),
			Height: core.Points(prefs.WindowHeight),
		}),
	}
	if prefs.WindowMaximized {
		windowOpts = append(windowOpts, nsgo.WindowMaximized())
	}
	if diagnostic {
		windowOpts = append(windowOpts, nsgo.PerformanceMonitor())
	}

	var (
		prof        *uiprof.Recorder
		profileRec  *profiling.Recorder
		prefsStore  *config.PrefsStore
		resources   startup
		stopSignals func()
		initErr     error
	)

	// Stateful initialization lives inside the nsgo.Run callback so a duplicate
	// launch that hands off to the running instance never opens cache.db,
	// matrix.db, or flushes preferences over the active instance.
	nsgo.Run(func(cx *core.Scope) {
		if dataLock == nil {
			var lockErr error
			dataLock, lockErr = instance.Acquire(dirs.Data)
			if errors.Is(lockErr, instance.ErrAlreadyRunning) {
				log.Info().Str("data_dir", dirs.Data).Msg("Another Pingwink instance is already running")
				cx.Quit()
				return
			}
			if lockErr != nil {
				initErr = fmt.Errorf("acquire instance lock: %w", lockErr)
				cx.Quit()
				return
			}
		}

		stopSignals = quitOnSignal(cx, log)

		unfinishedLogs, err := applog.Unfinished(dirs.Logs)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to read how the last launch ended")
		}
		if err := applog.Prune(dirs.Logs); err != nil {
			log.Warn().Err(err).Str("dir", dirs.Logs).Msg("Failed to remove old log files")
		}
		if path, err := logFile.Open(dirs.Logs, time.Now()); err != nil {
			log.Warn().Err(err).Str("dir", dirs.Logs).Msg("Failed to open log file")
		} else {
			log.Info().
				Str("path", path).
				Str("version", pingwink.Version).
				Str("platform", runtime.GOOS+"/"+runtime.GOARCH).
				Msg("Logging to file")
		}

		if diagnostic {
			log.Info().Msg("Starting in diagnostic mode")
			var pErr error
			prof, pErr = uiprof.Open(dirs.Cache)
			if pErr != nil {
				log.Warn().Err(pErr).Msg("Failed to open UI trace recorder")
			} else {
				log.Info().Str("path", prof.Path()).Msg("UI trace recording enabled")
			}
			profileRec, pErr = profiling.Start(profiling.Dir(dirs.Cache), profiling.AllKinds)
			if pErr != nil {
				log.Warn().Err(pErr).Msg("Failed to start profile recording")
			} else {
				log.Info().Msg("Profile recording started")
			}
		}

		prefsStore = config.NewPrefsStore(dirs.Config, prefs)
		prefsStore.SetErrorHandler(func(err error) {
			log.Warn().Err(err).Msg("Failed to save preferences")
		})
		resources = startup{dirs: dirs, log: log, prefs: prefsStore, trace: prof}
		window := app.Window{
			Preferences: prefsStore, Open: resources.open,
			Report: lastExitReport(cx, log, unfinishedLogs),
		}
		nsgo.SetMainView(cx, window.Root)
	}, windowOpts...)

	if stopSignals != nil {
		stopSignals()
	}
	resources.close()
	if prefsStore != nil {
		prefsStore.Flush()
	}
	if err := profileRec.Stop(); err != nil {
		log.Warn().Err(err).Msg("Failed to save profile recording")
	} else if profileRec != nil {
		log.Info().Str("path", profiling.LatestDir(profiling.Dir(dirs.Cache))).Msg("Profile recording saved")
	}
	if prof != nil {
		counts, anomalies := prof.Summary()
		_ = prof.Close()
		log.Info().
			Str("path", prof.Path()).
			Interface("counts", counts).
			Interface("anomalies", anomalies).
			Msg("UI trace saved")
	}
	if dataLock != nil {
		_ = dataLock.Close()
	}
	if initErr != nil {
		log.Error().Err(initErr).Msg("Failed to start Pingwink")
	}
	_ = logFile.Close()
	if initErr != nil {
		os.Exit(1)
	}
}

// quitOnSignal asks nsgo to quit cleanly on termination signals so preferences,
// read positions, and the running marker flush before exit. A second signal
// restores the default handler so a hung shutdown can still be killed.
func quitOnSignal(cx *core.Scope, log zerolog.Logger) func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-ch:
			signal.Stop(ch)
			log.Info().Stringer("signal", sig).Msg("Received termination signal, quitting")
			cx.Post(cx.Quit)
		case <-done:
		}
	}()
	return func() {
		signal.Stop(ch)
		close(done)
	}
}

// lastExitReport gathers what the last launch left when it crashed or was
// killed: its unfinished log, and the crash traces nsgo kept, which it
// acknowledges so the next launch does not offer them again. Development
// builds keep no traces, and the logs directory nsgo reads for them may be
// another app's.
func lastExitReport(cx *core.Scope, log zerolog.Logger, logs []string) applog.ExitReport {
	report := applog.ExitReport{Logs: logs}
	if len(logs) > 0 {
		log.Warn().Strs("logs", logs).Msg("Last launch did not exit cleanly")
	}
	if core.App().Development {
		return report
	}
	crashes, err := cx.CrashReports()
	if err != nil {
		log.Warn().Err(err).Msg("Failed to list crash reports")
	}
	for _, c := range crashes {
		text, err := readCrash(c)
		if err != nil {
			log.Warn().Err(err).Time("crash_time", c.Time).Msg("Failed to read crash report")
			continue
		}
		log.Warn().Time("crash_time", c.Time).Str("kind", c.Kind).Str("crash_version", c.Version).Msg("Last launch crashed")
		report.Crashes = append(report.Crashes, applog.Crash{Time: c.Time, Text: text})
		if err := c.Acknowledge(); err != nil {
			log.Warn().Err(err).Msg("Failed to remove crash report")
		}
	}
	return report
}

// maxCrashBytes bounds a trace kept in memory; a trace of every goroutine
// stays far below it.
const maxCrashBytes = 4 << 20

func readCrash(c core.CrashReport) ([]byte, error) {
	rc, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	header := fmt.Sprintf("Version: %s\nBuild: %s\nPlatform: %s\nKind: %s\nTime: %s\n\n",
		c.Version, c.Build, c.Platform, c.Kind, c.Time.Format(time.RFC3339))
	body, err := io.ReadAll(io.LimitReader(rc, maxCrashBytes))
	return append([]byte(header), body...), err
}
