// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package schemes

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/rs/zerolog/log"

	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
)

// schemes.MaxFileBytes bounds a scheme file; a real one is about 2 KB.
const MaxFileBytes = 64 << 10

// schemes.Dir holds the scheme files the user imported, or is "" where
// the app has no config directory.
func Dir(configDir string) string {
	if configDir == "" {
		return ""
	}
	return filepath.Join(configDir, "schemes")
}

// schemes.Load is the built-in schemes and the ones the user imported.
func Load(configDir string) theme.Registry {
	dir := Dir(configDir)
	if dir == "" {
		return theme.Builtin
	}
	custom, errs := theme.LoadDir(dir)
	for _, err := range errs {
		log.Warn().Err(err).Msg("Skipping color scheme file")
	}
	return theme.Builtin.WithCustom(custom)
}

// schemes.Host is what the color schemes need from the window.
type Host struct {
	ConfigDir string
	// Schemes are the built-in and imported schemes. Imports change it.
	Schemes *core.Signal[theme.Registry]
	// Active are the schemes on offer, and Variant the one shown.
	Active  func(cx *core.Scope) theme.Registry
	Variant func(cx *core.Scope, dark bool) theme.Variant
	Look    func(cx *core.Scope) theme.Look
	IsDark  func(cx *core.Scope) bool
	// Chosen is the ID the user picked, or "" for the default.
	Chosen      func(dark bool) string
	SetScheme   func(dark bool, id string)
	Contrast    func() config.Contrast
	SetContrast func(config.Contrast)

	// Locked reports whether settings.json sets key. LockedRow shows such a
	// setting, and Lockable shows row until it is locked.
	Locked    func(key string) bool
	LockedRow func(cx *core.Scope, title, value func() string) core.Node
	Lockable  func(cx *core.Scope, key string, title, value func() string, row core.Node) core.Node

	Share func(name, subtitle string, data []byte)
	Toast func(text string)
}

func (host Host) saveSchemeFile(cx *core.Scope, name string, data []byte, failMsg func(*core.Scope) string) {
	cx.SaveFile(core.SaveOptions{
		Name:      name,
		MIME:      "text/yaml",
		Types:     []string{theme.SchemeFileExt},
		TypesName: locales.AppearanceSchemeFileType(cx),
		Data:      data,
	}, func(saved bool, path string, err error) {
		switch {
		case err != nil:
			log.Warn().Err(err).Str("name", name).Msg("Could not save color scheme")
			host.Toast(failMsg(cx))
		case saved:
			host.Toast(locales.DlSavedToast(cx, format.SavedName(path, name)))
		}
	})
}

// saveExampleScheme writes a copy of the bundled color scheme template to
// the path the user chooses.
func (host Host) saveExampleScheme(cx *core.Scope) {
	host.saveSchemeFile(cx, "example"+theme.SchemeFileExt, assets.SchemeExample, locales.AppearanceSchemeExampleSaveFailed)
}

// schemeExportData encodes all variants of family as a .crychic_theme.yaml
// file, keeping the original family name.
func (host Host) schemeExportData(family string, selected theme.Variant) (filename string, data []byte, err error) {
	if selected.ID == "" {
		return "", nil, theme.ErrNotSchemeFile
	}
	name := strings.TrimSpace(family)
	if name == "" {
		name = strings.TrimSpace(selected.Name)
	}
	var vs []theme.Variant
	for _, v := range host.Schemes.Get().Variants {
		if v.Family == family {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		vs = []theme.Variant{selected}
	}
	slug := theme.Slug(name)
	if slug == "" {
		slug = theme.Slug(selected.Name)
	}
	if slug == "" {
		slug = "scheme"
	}
	data, err = theme.FormatVariants(vs)
	if err != nil {
		return "", nil, err
	}
	return slug + theme.SchemeFileExt, data, nil
}

func (host Host) exportScheme(cx *core.Scope, family string, selected theme.Variant) {
	name, data, err := host.schemeExportData(family, selected)
	if err != nil {
		log.Warn().Err(err).Str("family", family).Msg("Could not format color scheme")
		host.Toast(locales.AppearanceSchemeExportFailed(cx))
		return
	}
	host.saveSchemeFile(cx, name, data, locales.AppearanceSchemeExportFailed)
}

func (host Host) openShareScheme(cx *core.Scope, family string, selected theme.Variant) {
	name, data, err := host.schemeExportData(family, selected)
	if err != nil {
		log.Warn().Err(err).Str("family", family).Msg("Could not format color scheme")
		host.Toast(locales.AppearanceSchemeExportFailed(cx))
		return
	}
	subtitle := strings.TrimSpace(family)
	if subtitle == "" {
		subtitle = strings.TrimSpace(selected.Name)
	}
	host.Share(name, subtitle, data)
}

func schemeHasLowContrast(vs []theme.Variant) bool {
	return slices.ContainsFunc(vs, func(v theme.Variant) bool {
		return !theme.HasReadableContrast(v)
	})
}

func (host Host) ApplyImported(cx *core.Scope, vs []theme.Variant, targetDark bool) {
	if len(vs) == 0 {
		return
	}
	if schemeHasLowContrast(vs) {
		host.Toast(locales.AppearanceSchemeLowContrast(cx, vs[0].Family))
		return
	}
	curID := host.Variant(cx, targetDark).ID
	var picked string
	for _, v := range vs {
		if v.Dark != targetDark {
			continue
		}
		if v.ID == curID {
			picked = v.ID
			break
		}
		if picked == "" {
			picked = v.ID
		}
	}
	if picked != "" {
		host.SetScheme(targetDark, picked)
	}
	host.Toast(locales.AppearanceSchemeImported(cx, vs[0].Family))
}

func (host Host) ShowImportError(cx *core.Scope, err error) {
	log.Warn().Err(err).Msg("Could not import color scheme")
	if errors.Is(err, theme.ErrNotSchemeFile) || errors.Is(err, mxmedia.ErrMediaTooLarge) {
		host.Toast(locales.AppearanceSchemeInvalid(cx))
	} else {
		host.Toast(locales.AppearanceSchemeImportFailed(cx))
	}
}

// pickSchemeFile imports a scheme file the user picks and shows it in the
// appearance being edited, where it has a variant.
func (host Host) pickSchemeFile(cx *core.Scope, dark bool) {
	cx.PickFiles(core.PickFilesOptions{
		Types:     []string{theme.SchemeFileExt, ".yaml", ".yml"},
		TypesName: locales.AppearanceSchemeFileType(cx),
		Title:     locales.AppearanceImportScheme(cx),
		Button:    locales.CommonSelect(cx),
	}, func(files []core.File, err error) {
		if err != nil || len(files) == 0 {
			return
		}
		vs, err := host.ImportFile(files[0])
		if err != nil {
			host.ShowImportError(cx, err)
			return
		}
		host.ApplyImported(cx, vs, dark)
	})
}

func (host Host) ImportFile(file core.File) ([]theme.Variant, error) {
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(src, MaxFileBytes+1))
	if err = errors.Join(err, src.Close()); err != nil {
		return nil, err
	}
	return host.ImportBytes(data)
}

func (host Host) ImportBytes(data []byte) ([]theme.Variant, error) {
	dir := Dir(host.ConfigDir)
	if dir == "" {
		return nil, errors.New("no config directory")
	}
	if len(data) > MaxFileBytes {
		return nil, theme.ErrNotSchemeFile
	}
	vs, err := theme.ParseFile(data)
	if err != nil {
		return nil, err
	}
	slug := theme.Slug(vs[0].Family)
	// Merge per-variant when an existing custom file for this family already
	// exists so incremental light/dark or flavor patches do not discard others.
	merged := mergeCustomSchemeFile(dir, slug, vs)
	// Re-encode parsed variants so only canonical YAML reaches disk.
	canonical, err := theme.FormatVariants(merged)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, slug+theme.SchemeFileExt), canonical, 0o600); err != nil {
		return nil, err
	}
	for _, legacyExt := range []string{".yaml", ".yml"} {
		_ = os.Remove(filepath.Join(dir, slug+legacyExt))
	}
	host.Schemes.Set(Load(host.ConfigDir))
	return vs, nil
}

func mergeCustomSchemeFile(dir, slug string, incoming []theme.Variant) []theme.Variant {
	for _, ext := range []string{theme.SchemeFileExt, ".yaml", ".yml"} {
		raw, err := os.ReadFile(filepath.Join(dir, slug+ext))
		if err != nil {
			continue
		}
		existing, err := theme.ParseFile(raw)
		if err != nil || len(existing) == 0 {
			break
		}
		out := slices.Clone(existing)
		for _, v := range incoming {
			replaced := false
			for i := range out {
				if out[i].ID == v.ID {
					out[i] = v
					replaced = true
					break
				}
			}
			if !replaced {
				out = append(out, v)
			}
		}
		return out
	}
	return incoming
}

// removeScheme deletes an imported family; overridden built-in variants
// revert in place, while custom-only variants fall back to the default.
func (host Host) removeScheme(cx *core.Scope, family string) {
	dir, slug := Dir(host.ConfigDir), theme.Slug(family)
	for _, ext := range []string{theme.SchemeFileExt, ".yaml", ".yml"} {
		err := os.Remove(filepath.Join(dir, slug+ext))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn().Err(err).Msg("Could not remove color scheme")
			host.Toast(locales.AppearanceSchemeRemoveFailed(cx))
			return
		}
	}
	next := Load(host.ConfigDir)
	host.Schemes.Set(next)
	for _, dark := range []bool{false, true} {
		chosen := host.Chosen(dark)
		if chosen != "" && next.Lookup(chosen, dark).ID != chosen {
			host.SetScheme(dark, "")
		}
	}
	host.Toast(locales.AppearanceSchemeRemoved(cx, family))
}
