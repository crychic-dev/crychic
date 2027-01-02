// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

type parsedUIFile struct {
	name string
	file *ast.File
}

// parseProductionUIFiles parses internal/ui and its subpackages. Files are
// named by their slash-separated path below internal/ui.
func parseProductionUIFiles(t *testing.T) (*token.FileSet, []parsedUIFile) {
	t.Helper()
	uiDir := filepath.Join("..", "ui")
	fset := token.NewFileSet()
	var files []parsedUIFile
	err := filepath.WalkDir(uiDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(uiDir, path)
		if err != nil {
			return err
		}
		files = append(files, parsedUIFile{name: filepath.ToSlash(name), file: f})
		return nil
	})
	if err != nil {
		t.Fatalf("parse %s: %v", uiDir, err)
	}
	if len(files) == 0 {
		t.Fatal("no production Go files found in internal/ui")
	}
	return fset, files
}

func checkExactAllowlist(t *testing.T, rule string, counts map[string]int, sites map[string][]string, allow map[string]int) {
	t.Helper()
	var names []string
	seen := make(map[string]struct{}, len(counts)+len(allow))
	for k := range counts {
		seen[k] = struct{}{}
	}
	for k := range allow {
		seen[k] = struct{}{}
	}
	for k := range seen {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		got := counts[name]
		want := allow[name]
		if got > want {
			t.Errorf("%s: %s has %d occurrence(s), allowlist permits %d:\n  %s", rule, name, got, want, strings.Join(sites[name], "\n  "))
		} else if got < want {
			t.Errorf("%s: stale allowlist for %s (got %d, allowlist says %d); tighten the allowlist", rule, name, got, want)
		}
	}
}

func isSelectorCall(call *ast.CallExpr, method string) (*ast.SelectorExpr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != method {
		return nil, false
	}
	return sel, true
}

func isCoreScopeType(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "core" && sel.Sel.Name == "Scope"
}

// TestUIViewsDoNotReadGlobalRev ensures UI views subscribe to domain revision
// observers (a.observe*()) rather than the monolithic a.rev signal.
func TestUIViewsDoNotReadGlobalRev(t *testing.T) {
	fset, files := parseProductionUIFiles(t)
	counts := make(map[string]int)
	sites := make(map[string][]string)

	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			getSel, ok := isSelectorCall(call, "Get")
			if !ok {
				return true
			}
			revSel, ok := getSel.X.(*ast.SelectorExpr)
			if !ok || revSel.Sel.Name != "rev" {
				return true
			}
			counts[pf.name]++
			pos := fset.Position(call.Pos())
			sites[pf.name] = append(sites[pf.name], fmt.Sprintf("%s:%d", pf.name, pos.Line))
			return true
		})
	}

	checkExactAllowlist(t, "global a.rev.Get()", counts, sites, map[string]int{
		"host.go": 1, // observeDomain fallback when a test constructs App without domain signals
	})
}

// TestUINoBareAfterFunc ensures UI code schedules replaceable timers via
// scopeTimer / newDelayedFlag instead of raw cx.AfterFunc.
func TestUINoBareAfterFunc(t *testing.T) {
	fset, files := parseProductionUIFiles(t)
	counts := make(map[string]int)
	sites := make(map[string][]string)

	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := isSelectorCall(call, "AfterFunc")
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "context" {
				return true
			}
			counts[pf.name]++
			pos := fset.Position(call.Pos())
			sites[pf.name] = append(sites[pf.name], fmt.Sprintf("%s:%d", pf.name, pos.Line))
			return true
		})
	}

	checkExactAllowlist(t, "bare AfterFunc()", counts, sites, map[string]int{
		"kit/timer.go": 1, // underlying ScopeTimer implementation
	})
}

// TestUINoGlobalAnimateLayout forbids tree-wide Scope.AnimateLayout calls so
// layout motion stays scoped to a container core.Ref.
func TestUINoGlobalAnimateLayout(t *testing.T) {
	fset, files := parseProductionUIFiles(t)

	for _, pf := range files {
		var scopeStack []map[string]bool
		var walk func(ast.Node)
		walk = func(node ast.Node) {
			if node == nil {
				return
			}
			pushed := false
			switch fn := node.(type) {
			case *ast.FuncDecl:
				scopes := make(map[string]bool)
				if fn.Type != nil && fn.Type.Params != nil {
					for _, field := range fn.Type.Params.List {
						if isCoreScopeType(field.Type) {
							for _, id := range field.Names {
								scopes[id.Name] = true
							}
						}
					}
				}
				scopeStack = append(scopeStack, scopes)
				pushed = true
			case *ast.FuncLit:
				scopes := make(map[string]bool)
				if fn.Type != nil && fn.Type.Params != nil {
					for _, field := range fn.Type.Params.List {
						if isCoreScopeType(field.Type) {
							for _, id := range field.Names {
								scopes[id.Name] = true
							}
						}
					}
				}
				scopeStack = append(scopeStack, scopes)
				pushed = true
			case *ast.CallExpr:
				if sel, ok := isSelectorCall(fn, "AnimateLayout"); ok {
					if ident, ok := sel.X.(*ast.Ident); ok {
						isScope := ident.Name == "cx" || strings.HasSuffix(ident.Name, "Cx")
						for i := len(scopeStack) - 1; i >= 0 && !isScope; i-- {
							if scopeStack[i][ident.Name] {
								isScope = true
							}
						}
						if isScope {
							pos := fset.Position(fn.Pos())
							t.Errorf("global Scope.AnimateLayout forbidden at %s:%d; scope to a container *core.Ref instead", pf.name, pos.Line)
						}
					}
				}
			}
			ast.Inspect(node, func(child ast.Node) bool {
				if child == nil || child == node {
					return true
				}
				switch child.(type) {
				case *ast.FuncDecl, *ast.FuncLit, *ast.CallExpr:
					walk(child)
					return false
				}
				return true
			})
			if pushed {
				scopeStack = scopeStack[:len(scopeStack)-1]
			}
		}
		walk(pf.file)
	}
}

// TestUINoDirectSetKeyboardFloor forbids raw surface-wide SetKeyboardFloor
// writes outside keyboard_floor.go; use scope-bound reserveKeyboardFloor instead.
func TestUINoDirectSetKeyboardFloor(t *testing.T) {
	fset, files := parseProductionUIFiles(t)
	counts := make(map[string]int)
	sites := make(map[string][]string)
	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if _, ok := isSelectorCall(call, "SetKeyboardFloor"); ok {
				counts[pf.name]++
				pos := fset.Position(call.Pos())
				sites[pf.name] = append(sites[pf.name], fmt.Sprintf("%s:%d", pf.name, pos.Line))
			}
			return true
		})
	}
	checkExactAllowlist(t, "direct SetKeyboardFloor()", counts, sites, map[string]int{
		"keyboard_floor.go": 1, // underlying reserveKeyboardFloor implementation
	})
}

// TestUIOnLayoutAllowlist locks down every remaining OnLayout callback in
// internal/ui so geometry-driven layouts use LayoutBuilder / WatchScroll /
// List.ResizePolicy / OnContentLayout instead.
func TestUIOnLayoutAllowlist(t *testing.T) {
	fset, files := parseProductionUIFiles(t)
	counts := make(map[string]int)
	sites := make(map[string][]string)

	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok || id.Name != "OnLayout" {
				return true
			}
			counts[pf.name]++
			pos := fset.Position(kv.Pos())
			sites[pf.name] = append(sites[pf.name], fmt.Sprintf("%s:%d", pf.name, pos.Line))
			return true
		})
	}

	checkExactAllowlist(t, "OnLayout callback", counts, sites, map[string]int{
		"chat.go":           1, // timeline list viewport dimensions & deferred initial restore trigger
		"message_export.go": 1, // PNG export capture height measurement
		"message_row.go":    2, // trailing meta size observation + sticky avatar head body Y
	})
}

// TestUIPrimitivesStayDomainFree ensures internal/ui/kit and the headless UI
// helpers stay free of Matrix, state, config, and hicli dependencies.
func TestUIPrimitivesStayDomainFree(t *testing.T) {
	_, files := parseProductionUIFiles(t)
	byName := make(map[string]*ast.File, len(files))
	for _, pf := range files {
		byName[pf.name] = pf.file
	}

	primitives := []string{
		"back_stack.go",
		"catch_boundary.go",
		"chat_bottom_metrics.go",
		"chat_composer_attachments.go",
		"dialog_nav.go",
		"drag_select.go",
		"media_scrubber.go",
		"motion.go",
		"popup_shell.go",
		"ui_context.go",
	}
	for _, pf := range files {
		if strings.HasPrefix(pf.name, "kit/") {
			primitives = append(primitives, pf.name)
		}
	}
	bannedPrefixes := []string{
		mod + "state",
		mod + "matrix",
		mod + "config",
		mod + "hicli",
		"maunium.net/go/mautrix",
	}

	for _, name := range primitives {
		f, ok := byName[name]
		if !ok {
			t.Errorf("expected UI primitive file %s not found; update allowlist if renamed or removed", name)
			continue
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, banned := range bannedPrefixes {
				if path == banned || strings.HasPrefix(path, banned+"/") {
					t.Errorf("UI primitive %s must not import domain package %q", name, path)
				}
			}
		}
	}
}

// TestUIFeaturesStayIndependent lets a feature package below internal/ui use
// only the shared UI packages, so changing one feature never reaches another.
// Pictures are shared too, but are themselves built from the other shared ones.
func TestUIFeaturesStayIndependent(t *testing.T) {
	shared := []string{mod + "ui/format", mod + "ui/kit"}
	const pictures = mod + "ui/mediaview"
	_, files := parseProductionUIFiles(t)
	for _, pf := range files {
		dir, _, ok := strings.Cut(pf.name, "/")
		if !ok {
			continue
		}
		for _, imp := range pf.file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil || path != mod+"ui" && !strings.HasPrefix(path, mod+"ui/") {
				continue
			}
			allowed := slices.Contains(shared, path) || path == pictures && dir != "mediaview"
			if !allowed || slices.Contains(shared, mod+"ui/"+dir) {
				t.Errorf("%s must not import %s", pf.name, path)
			}
		}
	}
}

// bridgedThemeRoles matches the 31 semantic roles bridged in internal/theme/roles.go
// via theme.Color* tokens.
var bridgedThemeRoles = map[string]bool{
	"Rail":          true,
	"Sidebar":       true,
	"View":          true,
	"Card":          true,
	"Popover":       true,
	"Field":         true,
	"Fill":          true,
	"FillStrong":    true,
	"FillStronger":  true,
	"Hover":         true,
	"Active":        true,
	"Hairline":      true,
	"Border":        true,
	"Raised":        true,
	"Text":          true,
	"TextSecondary": true,
	"TextMuted":     true,
	"TextSubtle":    true,
	"TextFaint":     true,
	"Accent":        true,
	"AccentHover":   true,
	"AccentPressed": true,
	"OnAccent":      true,
	"Focus":         true,
	"Selection":     true,
	"Danger":        true,
	"Warning":       true,
	"Success":       true,
	"Info":          true,
	"Shadow":        true,
	"OnIdentity":    true,
	"Inset":         true,
	"Knob":          true,
}

func isStaticRoleStyleFunc(fn *ast.FuncLit) bool {
	if fn.Body == nil || len(fn.Body.List) == 0 || len(fn.Body.List) > 2 {
		return false
	}
	rolesVar := ""
	idx := 0
	if len(fn.Body.List) == 2 {
		assign, ok := fn.Body.List[0].(*ast.AssignStmt)
		if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return false
		}
		id, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || !isRolesCall(assign.Rhs[0]) {
			return false
		}
		rolesVar = id.Name
		idx = 1
	}
	ret, ok := fn.Body.List[idx].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	cl, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok || !isCoreStyleType(cl.Type) {
		return false
	}
	usedRole := false
	okExpr := true
	var checkExpr func(ast.Expr)
	checkExpr = func(e ast.Expr) {
		if !okExpr || e == nil {
			return
		}
		switch x := e.(type) {
		case *ast.BasicLit:
		case *ast.Ident:
			// Allow constants / nil / booleans; reject dynamic local vars except rolesVar.
			if x.Name == "true" || x.Name == "false" || x.Name == "nil" {
				return
			}
			// Package-level or constant identifiers (e.g. avatarSize) are static,
			// but local signals/vars cannot be distinguished without go/types.
			// Keep check conservative: only allow known static helpers or literals.
			okExpr = false
		case *ast.UnaryExpr:
			checkExpr(x.X)
		case *ast.BinaryExpr:
			checkExpr(x.X)
			checkExpr(x.Y)
		case *ast.ParenExpr:
			checkExpr(x.X)
		case *ast.CompositeLit:
			if !isStaticCompositeType(x.Type) {
				okExpr = false
				return
			}
			for _, elt := range x.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					checkExpr(kv.Value)
				} else {
					checkExpr(elt)
				}
			}
		case *ast.SelectorExpr:
			if rolesVar != "" {
				if id, ok := x.X.(*ast.Ident); ok && id.Name == rolesVar {
					if !bridgedThemeRoles[x.Sel.Name] {
						okExpr = false
						return
					}
					usedRole = true
					return
				}
			}
			if isRolesCall(x.X) {
				if !bridgedThemeRoles[x.Sel.Name] {
					okExpr = false
					return
				}
				usedRole = true
				return
			}
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "core" || id.Name == "theme") {
				return
			}
			okExpr = false
		case *ast.CallExpr:
			if isStaticStyleHelper(x.Fun) {
				for _, arg := range x.Args {
					checkExpr(arg)
				}
				return
			}
			okExpr = false
		default:
			okExpr = false
		}
	}
	checkExpr(cl)
	return okExpr && usedRole
}

func isRolesCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		return id.Name == "uiRoles" && len(call.Args) == 1
	}
	_, ok = isSelectorCall(call, "roles")
	return ok && len(call.Args) == 0
}

func isCoreStyleType(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Style" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "core"
}

func isStaticCompositeType(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "core" && (sel.Sel.Name == "Style" || sel.Sel.Name == "Edges" || sel.Sel.Name == "EnvEdges" || sel.Sel.Name == "Transition")
}

func isStaticStyleHelper(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.Ident:
		switch f.Name {
		case "uiPt", "edgesXY", "edgesAll":
			return true
		}
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok && id.Name == "core" {
			switch f.Sel.Name {
			case "Pt", "Pct", "Alpha", "Shrink", "All", "Symmetric", "Points":
				return true
			}
		}
	}
	return false
}

// TestUINoPureThemeRoleStyleFunc prevents pure theme-role StyleFunc closures
// from creeping back into internal/ui; use static Style with theme.Color* instead.
func TestUINoPureThemeRoleStyleFunc(t *testing.T) {
	fset, files := parseProductionUIFiles(t)
	var hits []string
	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok || id.Name != "StyleFunc" {
				return true
			}
			fn, ok := kv.Value.(*ast.FuncLit)
			if !ok {
				return true
			}
			if isStaticRoleStyleFunc(fn) {
				pos := fset.Position(kv.Pos())
				hits = append(hits, fmt.Sprintf("%s:%d", pf.name, pos.Line))
			}
			return true
		})
	}
	if len(hits) > 0 {
		t.Errorf("found %d pure theme-role StyleFunc closure(s); replace with static Style + theme.Color*:\n  %s", len(hits), strings.Join(hits, "\n  "))
	}
}

func parseUITestFiles(t *testing.T) (*token.FileSet, []parsedUIFile) {
	t.Helper()
	uiDir := filepath.Join("..", "ui")
	fset := token.NewFileSet()
	entries, err := filepath.Glob(filepath.Join(uiDir, "*_test.go"))
	if err != nil {
		t.Fatalf("glob %s: %v", uiDir, err)
	}
	sort.Strings(entries)
	files := make([]parsedUIFile, 0, len(entries))
	for _, path := range entries {
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		files = append(files, parsedUIFile{name: filepath.Base(path), file: f})
	}
	if len(files) == 0 {
		t.Fatal("no test files found in internal/ui")
	}
	return fset, files
}

func isTopLevelTestFunc(fd *ast.FuncDecl) (paramName string, ok bool) {
	if fd.Recv != nil || fd.Body == nil || fd.Name == nil {
		return "", false
	}
	name := fd.Name.Name
	if !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return "", false
	}
	if len(name) > len("Test") {
		r, _ := utf8.DecodeRuneInString(name[len("Test"):])
		if unicode.IsLower(r) {
			return "", false
		}
	}
	if fd.Type == nil || fd.Type.Params == nil || len(fd.Type.Params.List) != 1 {
		return "", false
	}
	param := fd.Type.Params.List[0]
	if len(param.Names) != 1 {
		return "", false
	}
	star, ok := param.Type.(*ast.StarExpr)
	if !ok {
		return "", false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "testing" || sel.Sel.Name != "T" {
		return "", false
	}
	return param.Names[0].Name, true
}

func callsTopLevelParallel(body *ast.BlockStmt, paramName string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return true
		}
		sel, ok := isSelectorCall(call, "Parallel")
		if !ok {
			return true
		}
		if recv, ok := sel.X.(*ast.Ident); ok && recv.Name == paramName {
			found = true
			return false
		}
		return true
	})
	return found
}

// TestUITestsRunInParallel requires every top-level Test* function in
// internal/ui to call t.Parallel() unless its file is in the serial allowlist
// for process-global state mutations (package hooks, nsgotest singletons,
// default loggers, runtime/network globals, or env vars).
func TestUITestsRunInParallel(t *testing.T) {
	fset, files := parseUITestFiles(t)
	counts := make(map[string]int)
	sites := make(map[string][]string)

	for _, pf := range files {
		for _, decl := range pf.file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			paramName, ok := isTopLevelTestFunc(fd)
			if !ok {
				continue
			}
			if !callsTopLevelParallel(fd.Body, paramName) {
				counts[pf.name]++
				pos := fset.Position(fd.Pos())
				sites[pf.name] = append(sites[pf.name], fmt.Sprintf("%s:%d (%s)", pf.name, pos.Line, fd.Name.Name))
			}
		}
	}

	checkExactAllowlist(t, "serial internal/ui test (add t.Parallel() or justify global state)", counts, sites, map[string]int{
		"account_relogin_test.go":              1,  // appStarted
		"app_update_test.go":                   1,  // crychic.Channel
		"audio_dock_test.go":                   3,  // canDecodeImage, canPlay
		"back_stack_test.go":                   1,  // nsgotest.MicrophoneInput
		"background_notifications_test.go":     2,  // nsgotest.BackgroundRefresh, nsgotest.Push
		"call_stage_overlay_test.go":           10, // nsgotest.MicrophoneInput
		"call_stats_test.go":                   3,  // nsgotest.MicrophoneInput
		"call_stream_selection_test.go":        1,  // nsgotest.MicrophoneInput
		"calls_test.go":                        20, // nsgotest.MicrophoneInput
		"catch_boundary_test.go":               1,  // log.SetOutput, slog.SetDefault
		"chat_reply_test.go":                   1,  // testing.AllocsPerRun
		"composer_touch_test.go":               1,  // nsgotest.MicrophoneInput
		"diagnostics_test.go":                  2,  // profiling.Start
		"floating_material_test.go":            1,  // followBarBack
		"list_recycle_test.go":                 4,  // log.SetOutput
		"media_material_test.go":               2,  // nsgotest.MicrophoneInput
		"media_support_test.go":                1,  // canDecodeImage, canPlay
		"message_export_test.go":               1,  // t.Setenv
		"message_row_perf_test.go":             1,  // canDecodeImage, canPlay
		"message_row_recycle_test.go":          2,  // canDecodeImage, canPlay
		"push_test.go":                         4,  // nsgotest.Push, nsgotest.AndroidBackgroundControl
		"read_receipts_test.go":                1,  // canPlay
		"settings_about_test.go":               3,  // crychic.Channel
		"settings_development_native_test.go":  3,  // nativeComponentsProbe, voiceSupported
		"settings_development_test.go":         4,  // debug.SetMemoryLimit, netfault.Set
		"settings_network_test.go":             5,  // netproxy.InstallDefault, systemProxyDetectable
		"settings_transcription_test.go":       2,  // transcription.*Asset
		"settings_translation_models_test.go":  2,  // appleTranslateAvailable, newZeroConfigTranslationProvider
		"settings_translation_offline_test.go": 1,  // newOfflineTestProvider
		"settings_voice_test.go":               1,  // nsgotest.MicrophoneInput
		"status_pane_test.go":                  3,  // netproxy.InstallDefault, appStarted
		"vertical_bar_test.go":                 7,  // followBarBack
		"voice_record_test.go":                 18, // nsgotest.MicrophoneInput, canDecodeImage, canPlay
	})
}

// maxAppMethods only goes down. A new feature belongs in a package under
// internal/ui that takes a Host, as serverinfo does.
const maxAppMethods = 1640

func TestUIAppStopsGrowing(t *testing.T) {
	t.Parallel()
	_, files := parseProductionUIFiles(t)
	methods := 0
	for _, f := range files {
		if strings.Contains(f.name, "/") {
			continue
		}
		for _, decl := range f.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			if ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
				if recv, ok := ptr.X.(*ast.Ident); ok && recv.Name == "App" {
					methods++
				}
			}
		}
	}
	if methods > maxAppMethods {
		t.Errorf("ui.App has %d methods, more than %d; put the new ones in a package of their own", methods, maxAppMethods)
	}
	if methods < maxAppMethods {
		t.Errorf("ui.App has %d methods; lower maxAppMethods from %d to keep it there", methods, maxAppMethods)
	}
}

// TestUITimelineEntryAllowlist locks down timeline entry, background room
// warm-up, and read-position call sites in production internal/ui files so
// competing room loaders or premature read marking cannot creep back in.
func TestUITimelineEntryAllowlist(t *testing.T) {
	t.Parallel()
	fset, files := parseProductionUIFiles(t)

	type hits struct {
		counts map[string]int
		sites  map[string][]string
	}
	rules := []struct {
		method string
		allow  map[string]int
	}{
		{
			method: "OpenTimeline",
			allow: map[string]int{
				"chat_view_restore.go": 1, // chatView.openTimeline single backend entry point
			},
		},
		{
			method: "WarmRoomBackground",
			allow: map[string]int{
				"chat_view_restore.go": 1, // chatView.warmRoom post-landing background warm-up
			},
		},
		{
			method: "AdvanceReadPosition",
			allow: map[string]int{
				"chat_view.go":         1, // chatView.markRoomReadUpTo settled scroll/tail read advance
				"chat_view_restore.go": 1, // chatView.markLandingRead post-landing read advance
			},
		},
		{method: "EnsureRoomLoaded"},
		{method: "FocusMessage"},
		{method: "FocusReadMarker"},
		{method: "MarkRoomEnteredRead"},
	}

	byMethod := make(map[string]*hits, len(rules))
	for _, r := range rules {
		byMethod[r.method] = &hits{
			counts: make(map[string]int),
			sites:  make(map[string][]string),
		}
	}

	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			h, tracked := byMethod[sel.Sel.Name]
			if !tracked {
				return true
			}
			h.counts[pf.name]++
			pos := fset.Position(sel.Pos())
			h.sites[pf.name] = append(h.sites[pf.name], fmt.Sprintf("%s:%d", pf.name, pos.Line))
			return true
		})
	}

	for _, r := range rules {
		h := byMethod[r.method]
		checkExactAllowlist(t, r.method, h.counts, h.sites, r.allow)
	}
}

func exprMentionsIdent(expr ast.Expr, name string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
			return false
		}
		return true
	})
	return found
}

// TestUIMessageRowNoStaticSwipeAnimated ensures message_row*.go never attaches
// swipeStyle inside a static core.Style{..., Animated: ...} composite literal.
// Swipe AnimatedStyle must stay conditional inside StyleFunc so idle
// virtualized rows keep nsgo view pacing.
func TestUIMessageRowNoStaticSwipeAnimated(t *testing.T) {
	t.Parallel()
	fset, files := parseProductionUIFiles(t)

	matched := 0
	for _, pf := range files {
		if strings.Contains(pf.name, "/") || !strings.HasPrefix(pf.name, "message_row") {
			continue
		}
		matched++
		ast.Inspect(pf.file, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok || !isCoreStyleType(cl.Type) {
				return true
			}
			for _, elt := range cl.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok || key.Name != "Animated" {
					continue
				}
				if exprMentionsIdent(kv.Value, "swipeStyle") {
					pos := fset.Position(kv.Pos())
					t.Errorf("%s:%d sets Animated with swipeStyle in a core.Style literal; attach swipeStyle conditionally inside StyleFunc instead", pf.name, pos.Line)
				}
			}
			return true
		})
	}
	if matched == 0 {
		t.Fatal("no message_row*.go production files found in internal/ui")
	}
}

func isUncancellableContextCall(expr ast.Expr) bool {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = paren.X
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "context" && (sel.Sel.Name == "Background" || sel.Sel.Name == "TODO")
}

// TestUITimelineBackendCallsUseContext ensures production internal/ui calls to
// OpenTimeline and WarmRoomBackground never pass context.Background() or
// context.TODO() directly, keeping backend work bound to cancellable contexts.
func TestUITimelineBackendCallsUseContext(t *testing.T) {
	t.Parallel()
	fset, files := parseProductionUIFiles(t)

	isTimelineBackendMethod := func(name string) bool {
		return name == "OpenTimeline" || name == "WarmRoomBackground"
	}

	checkArgs := func(fileName, callee string, call *ast.CallExpr) {
		for _, arg := range call.Args {
			if isUncancellableContextCall(arg) {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d passes an uncancellable context directly to %s; derive a cancellable operation context instead", fileName, pos.Line, callee)
			}
		}
	}

	for _, pf := range files {
		var checkBody func(*ast.BlockStmt, map[string]string)
		checkBody = func(body *ast.BlockStmt, outer map[string]string) {
			if body == nil {
				return
			}
			aliases := make(map[string]string, len(outer))
			for k, v := range outer {
				aliases[k] = v
			}
			ast.Inspect(body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.FuncLit:
					checkBody(node.Body, aliases)
					return false
				case *ast.AssignStmt:
					for i := 0; i < len(node.Lhs) && i < len(node.Rhs); i++ {
						lhs, okL := node.Lhs[i].(*ast.Ident)
						rhs, okR := node.Rhs[i].(*ast.SelectorExpr)
						if okL && okR && isTimelineBackendMethod(rhs.Sel.Name) {
							aliases[lhs.Name] = rhs.Sel.Name
						}
					}
				case *ast.ValueSpec:
					for i := 0; i < len(node.Names) && i < len(node.Values); i++ {
						rhs, okR := node.Values[i].(*ast.SelectorExpr)
						if okR && isTimelineBackendMethod(rhs.Sel.Name) {
							aliases[node.Names[i].Name] = rhs.Sel.Name
						}
					}
				case *ast.CallExpr:
					if sel, ok := isSelectorCall(node, "OpenTimeline"); ok {
						checkArgs(pf.name, sel.Sel.Name, node)
					} else if sel, ok := isSelectorCall(node, "WarmRoomBackground"); ok {
						checkArgs(pf.name, sel.Sel.Name, node)
					} else if id, ok := node.Fun.(*ast.Ident); ok {
						if method, aliased := aliases[id.Name]; aliased {
							checkArgs(pf.name, method, node)
						}
					}
				}
				return true
			})
		}
		for _, decl := range pf.file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok {
				checkBody(fd.Body, nil)
			}
		}
	}
}
