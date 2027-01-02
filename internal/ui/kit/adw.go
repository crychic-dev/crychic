// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/dragdrop"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/locales"
	"crychic/internal/theme"
)

// TitledToggleRow renders a boxed-list row with a title above a
// full-width toggle group. Use it when titles or option labels are long.
func TitledToggleRow(cx *core.Scope, title func() string, opts []ToggleOption) core.Node {
	return Anchor(cx, title, core.View{
		LabelFunc: title,
		Style:     core.Style{Padding: EdgesXY(Pt(cx, FormRowInset), Pt(cx, 12)), Gap: Pt(cx, ControlGap)},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				Style:       core.Style{FontSize: Pt(cx, 13.5), FontWeight: core.FontWeightMedium, Color: theme.ColorText},
			},
			ToggleGroup(cx, opts...),
		},
	}, true)
}

// InlineToggleRow renders a boxed-list row with a title and an inline
// toggle group at its end. Use it only for groups whose rows all fit on one
// line at the usual container width, so sibling rows share one layout; on
// narrower containers the toggle group wraps under the title.
func InlineToggleRow(cx *core.Scope, title func() string, opts []ToggleOption) core.Node {
	return Anchor(cx, title, core.View{
		LabelFunc: title,
		Style: core.Style{
			Direction:      core.Row,
			Wrap:           core.Wrap,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			MinHeight:      core.Pt(Pt(cx, FormRowHeight)),
			Padding:        FormRowPadding(cx),
			ColumnGap:      Pt(cx, FormRowGap),
			RowGap:         Pt(cx, ControlGap),
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				Style:       core.Style{FontSize: Pt(cx, 14), FontWeight: core.FontWeightMedium, Color: theme.ColorText},
			},
			InlineToggleGroup(cx, title, opts...),
		},
	}, true)
}

// ButtonKind selects a Libadwaita button style class.
type ButtonKind uint8

const (
	ButtonRegular ButtonKind = iota
	ButtonSuggested
	ButtonDestructive
	ButtonFlat
)

func (k ButtonKind) variant() nsui.ButtonVariant {
	switch k {
	case ButtonSuggested:
		return nsui.ButtonPrimary
	case ButtonDestructive:
		return nsui.ButtonDanger
	case ButtonFlat:
		return nsui.ButtonGhost
	}
	return nsui.ButtonSecondary
}

type EntryValue interface {
	Get() string
	Set(string)
}

// EntryRow renders an AdwEntryRow with reactive title and placeholder.
func EntryRow(cx *core.Scope, title, placeholder func() string, sig EntryValue, password bool, onSubmit func()) core.Node {
	return EntryRowWithSuffix(cx, title, placeholder, sig, password, onSubmit, nil)
}

// EntryRowWithSuffix renders a GNOME HIG AdwEntryRow with reactive title,
// placeholder, and an optional trailing widget (such as a submit button or
// in-place spinner). Clicking anywhere on the row focuses the input.
func EntryRowWithSuffix(cx *core.Scope, title, placeholder func() string, sig EntryValue, password bool, onSubmit func(), suffix core.Node) core.Node {
	inputRef := new(core.Ref)
	input := core.Input{
		Ref:             inputRef,
		Value:           sig.Get,
		PlaceholderFunc: placeholder,
		OnChange:        sig.Set,
		OnSubmit:        func(string) { onSubmit() },
		Style: core.Style{
			Height:   core.Pt(Pt(cx, 24)),
			FontSize: Pt(cx, 14),
			Color:    theme.ColorText,
		},
	}
	var revealButton core.Node
	if password {
		revealed := core.NewSignal(cx, false)
		input.MaskedFunc = func() bool { return !revealed.Get() }
		revealButton = core.View{
			OnPress: func(core.PressEvent) { revealed.Set(!revealed.Get()) },
			Style: core.Style{
				Width:          core.Pt(Pt(cx, 30)),
				Height:         core.Pt(Pt(cx, 30)),
				CornerRadius:   Pt(cx, nsui.RadiusControl),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				Hover:          &core.Style{Background: theme.ColorActive},
			},
			Children: []core.Node{
				core.Icon{
					SVGFunc: func() *core.SVG {
						if revealed.Get() {
							return lucide.EyeOff()
						}
						return lucide.Eye()
					},
					Style: core.Style{FontSize: Pt(cx, 15), Color: theme.ColorTextMuted},
				},
			},
		}
	}

	children := []core.Node{
		core.View{
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: Pt(cx, 2)},
			Children: []core.Node{
				core.Text{
					ContentFunc: title,
					Style: core.Style{
						FontSize:   Pt(cx, 11.5),
						FontWeight: core.FontWeightMedium,
						Color:      theme.ColorTextMuted,
					},
				},
				TextInputMenu(cx, TextInputMenuOptions{Ref: inputRef}, input),
			},
		},
	}
	if revealButton != nil {
		children = append(children, revealButton)
	}
	if suffix != nil {
		children = append(children, suffix)
	}

	return Anchor(cx, title, core.View{
		NoFocus: true,
		OnPress: func(core.PressEvent) { inputRef.Focus() },
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			MinHeight:  core.Pt(Pt(cx, 54)),
			Padding:    core.Edges{Left: Pt(cx, FormRowInset), Right: Pt(cx, 10), Top: Pt(cx, 7), Bottom: Pt(cx, 7)},
			Gap:        Pt(cx, ControlGap),
			Hover:      &core.Style{Background: theme.ColorHover},
			Transition: TransitionBg(),
		},
		Children: children,
	}, true)
}

// PillButton renders a GNOME HIG .pill button sized to its label.
func PillButton(cx *core.Scope, label func() string, kind ButtonKind, onPress func()) core.Node {
	return PillButtonBusy(cx, label, kind, nil, onPress)
}

// PillButtonBusy is PillButton showing a spinner in place of a
// second press while busy returns true.
func PillButtonBusy(cx *core.Scope, label func() string, kind ButtonKind, busy func() bool, onPress func()) core.Node {
	return nsui.Button{
		TextFunc:  label,
		TextStyle: core.Style{FontSize: Pt(cx, 14), FontWeight: core.FontWeightBold},
		Variant:   kind.variant(),
		Size:      nsui.SizeLarge,
		Busy:      busy,
		Style:     core.Style{MinHeight: core.Pt(Pt(cx, 38)), MinWidth: core.Pt(Pt(cx, 140)), MaxWidth: core.Pct(100), CornerRadius: Pt(cx, nsui.RadiusFull), Cursor: core.CursorPointer, Disabled: &core.Style{Cursor: core.CursorDefault}},
		OnPress:   onPress,
	}
}

// CompactButton renders a standard inline Libadwaita button for action rows & dialog footers.
func CompactButton(cx *core.Scope, label func() string, kind ButtonKind, onPress func()) core.Node {
	return CompactButtonBusy(cx, label, kind, nil, nil, onPress)
}

func CompactButtonDisabled(cx *core.Scope, label func() string, kind ButtonKind, disabled func() bool, onPress func()) core.Node {
	return CompactButtonBusy(cx, label, kind, disabled, nil, onPress)
}

// CompactButtonBusy is CompactButton showing a spinner in place of a
// second press while busy returns true.
func CompactButtonBusy(cx *core.Scope, label func() string, kind ButtonKind, disabled, busy func() bool, onPress func()) core.Node {
	return nsui.Button{
		TextFunc:  label,
		TextStyle: core.Style{FontSize: Pt(cx, 13), FontWeight: core.FontWeightSemibold},
		Variant:   kind.variant(),
		Disabled:  disabled,
		Busy:      busy,
		Style:     core.Style{MinHeight: core.Pt(Pt(cx, 34)), CornerRadius: Pt(cx, nsui.RadiusControl), Cursor: core.CursorPointer, Disabled: &core.Style{Cursor: core.CursorDefault}},
		OnPress:   onPress,
	}
}

// CompactButtonToggle switches between two kinds of CompactButtonBusy,
// as nsui.Button's variant is fixed once built.
func CompactButtonToggle(cx *core.Scope, label func() string, on func() bool, onKind, offKind ButtonKind, disabled, busy func() bool, onPress func()) core.Node {
	return core.Show{
		When: on,
		Then: func(cx *core.Scope) core.Node {
			return CompactButtonBusy(cx, label, onKind, disabled, busy, onPress)
		},
		Else: func(cx *core.Scope) core.Node {
			return CompactButtonBusy(cx, label, offKind, disabled, busy, onPress)
		},
	}
}

func CloseButton(cx *core.Scope, onPress func()) core.Node {
	return FloatingIconButton(cx, "xmark", lucide.X, func() string { return locales.CommonClose(cx) }, onPress)
}

func FloatingBackButton(cx *core.Scope, onPress func()) core.Node {
	return FloatingIconButton(cx, "chevron.backward", lucide.ArrowLeft, func() string { return locales.CommonBack(cx) }, onPress)
}

// Leave mouse buttons to the dialog or root so MouseBack follows normal navigation.
func FloatingIconButton(cx *core.Scope, symbol string, icon func() *core.SVG, label func() string, onPress func()) base.Button {
	return base.Button{
		LabelFunc: label,
		Tooltip:   Tooltip(label),
		HitSlop:   TouchHitSlop(cx, IconButtonSize),
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		StyleFunc: func() core.Style {
			p := Roles(cx)
			active := &core.Style{Background: p.Active.Over(p.Fill)}
			dimmed := &core.Style{Opacity: core.Alpha(0.5), Cursor: core.CursorDefault}
			return core.Style{
				Width:          core.Pt(Pt(cx, IconButtonSize)),
				Height:         core.Pt(Pt(cx, IconButtonSize)),
				CornerRadius:   Pt(cx, nsui.RadiusControl),
				FlexShrink:     core.NoShrink,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				Background:     p.Fill,
				Color:          p.Text,
				FocusVisible:   nsui.FocusRing(-2),
				Hover:          &core.Style{Background: p.Hover.Over(p.Fill)},
				Active:         active,
				Pressed:        active,
				Disabled:       dimmed,
				AriaBusy:       dimmed,
				Transition:     TransitionBg(),
			}
		},
		Children: []core.Node{core.Icon{Symbol: &core.Symbol{Name: symbol}, SVGFunc: icon, Style: core.Style{FontSize: Pt(cx, 15)}}},
	}
}

type ToggleOption struct {
	Label     string
	LabelFunc func() string
	Active    func() bool
	// Disabled, when set and true, makes the segment insensitive.
	Disabled func() bool
	OnPress  func()
}

type toggleTrack struct {
	base.RadioGroup
	ref *core.Ref
}

func (track toggleTrack) Render(cx *core.Scope) core.Node {
	rendered := track.RadioGroup.Render(cx)
	view, ok := rendered.(core.View)
	if !ok {
		return rendered
	}
	view.Ref = track.ref
	return view
}

// ToggleGroup renders a Libadwaita-style exclusive segmented toggle group
// (borderless translucent Active track with a Raised selected segment) whose
// segments share the full available width.
func ToggleGroup(cx *core.Scope, options ...ToggleOption) core.Node {
	return ToggleGroupNode(cx, nil, false, options)
}

// InlineToggleGroup renders a compact, content-sized toggle group for use
// inside a row (the inline AdwToggleGroup appearance), e.g. a variant picker
// in an AdwActionRow suffix.
func InlineToggleGroup(cx *core.Scope, label func() string, options ...ToggleOption) core.Node {
	return ToggleGroupNode(cx, label, true, options)
}

func ToggleGroupNode(cx *core.Scope, label func() string, inline bool, options []ToggleOption) core.Node {
	activeIndex := func() int {
		for i, option := range options {
			if option.Active != nil && option.Active() {
				return i
			}
		}
		return -1
	}
	containerRef := new(core.Ref)
	previous := core.Untracked(cx, activeIndex)
	cx.Effect(func() {
		index := activeIndex()
		if index == previous {
			return
		}
		previous = index
		if index >= 0 && !nsui.ReduceMotion(cx) {
			containerRef.AnimateLayout(MotionIndicatorLayoutAnim())
		}
	})

	trackInset := Pt(cx, 3)
	track := core.Style{
		Direction:    core.Row,
		Gap:          Pt(cx, 2),
		Padding:      core.All(trackInset),
		CornerRadius: Pt(cx, InnerRadius) + trackInset,
		Background:   theme.ColorHover,
	}
	segment := core.Style{
		Group:          "adw-segment",
		Position:       core.Relative,
		Height:         core.Pt(Pt(cx, 30)),
		Padding:        EdgesXY(Pt(cx, 8), 0),
		CornerRadius:   Pt(cx, InnerRadius),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Cursor:         core.CursorPointer,
		Hover:          &core.Style{Background: theme.ColorHover},
		AriaChecked:    &core.Style{Background: core.Transparent},
		Disabled:       &core.Style{Opacity: core.Alpha(0.5), Cursor: core.CursorDefault},
		Transition:     TransitionBg(),
	}
	// Keep label metrics stable when the selection moves.
	text := core.Style{FontSize: Pt(cx, 12.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorTextMuted}
	selected := core.Style{Color: theme.ColorOnTonal}
	if inline {
		track.FlexShrink = core.NoShrink
		segment.Height, segment.Padding = core.Pt(Pt(cx, 28)), EdgesXY(Pt(cx, 12), 0)
		segment.FlexShrink, segment.MinWidth = core.NoShrink, core.Pt(Pt(cx, 48))
		text.FontSize = Pt(cx, 13)
	} else {
		// Start at each label's natural width and share only the spare space.
		segment.FlexGrow, segment.FlexShrink, segment.MinWidth = 1, core.Shrink(1), core.Pt(0)
		text.MinWidth, text.MaxWidth = core.Pt(0), core.Pct(100)
	}
	text.GroupStyle = &core.GroupStyle{Name: segment.Group, Checked: &selected}
	thumbMatchID := NextMotionMatchID("adw-toggle-thumb")
	thumb := func(cx *core.Scope) core.Node {
		return core.View{
			MatchID: thumbMatchID,
			Style: core.Style{
				Position:      core.Absolute,
				Top:           core.Pt(0),
				Right:         core.Pt(0),
				Bottom:        core.Pt(0),
				Left:          core.Pt(0),
				CornerRadius:  segment.CornerRadius,
				Background:    theme.ColorTonal,
				PointerEvents: core.PointerEventsNone,
				Shadows:       []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: Pt(cx, 3), Color: NamedColor(cx, theme.RoleShadow)}},
			},
		}
	}
	segments := make([]core.Node, len(options))
	for i, option := range options {
		checked := func() bool { return option.Active != nil && option.Active() }
		radio := base.Radio{
			Label:     option.Label,
			LabelFunc: option.LabelFunc,
			Checked:   checked,
			Disabled:  option.Disabled,
			Style:     segment,
			OnChange: func(bool) {
				if option.OnPress != nil {
					mobile.PlayHaptic(cx, mobile.HapticSelection)
					option.OnPress()
				}
			},
			Children: []core.Node{
				core.Show{When: checked, Then: thumb},
				core.Text{Content: option.Label, ContentFunc: option.LabelFunc, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: text},
			},
		}
		// Radio only reports changes. Reapplying a preset can also clear an
		// input error (the power-level editor) without a selection haptic.
		segments[i] = core.Func(func(cx *core.Scope) core.Node {
			rendered := radio.Render(cx)
			view, ok := rendered.(core.View)
			if !ok || view.OnPress == nil || option.OnPress == nil {
				return rendered
			}
			press := view.OnPress
			view.OnPress = func(e core.PressEvent) {
				if core.Untracked(cx, checked) {
					option.OnPress()
					return
				}
				press(e)
			}
			return view
		})
	}
	return toggleTrack{
		RadioGroup: base.RadioGroup{LabelFunc: label, Style: track, Children: segments},
		ref:        containerRef,
	}
}

// StatusPage renders an AdwStatusPage with reactive title and description.
func StatusPage(cx *core.Scope, icon func() *core.SVG, title, description func() string) core.Node {
	return core.View{
		Style: core.Style{
			FlexGrow:       1,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Padding:        core.All(Pt(cx, 36)),
			Gap:            Pt(cx, 10),
		},
		Children: []core.Node{
			core.Icon{
				SVG:   icon(),
				Style: core.Style{FontSize: Pt(cx, 48), Color: theme.ColorTextFaint},
			},
			core.Text{
				ContentFunc: title,
				Style: core.Style{
					FontSize:   Pt(cx, 20),
					FontWeight: core.FontWeightBold,
					Color:      theme.ColorText,
					Margin:     core.Edges{Top: Pt(cx, 6)},
				},
			},
			core.Text{
				ContentFunc: description,
				Style: core.Style{
					FontSize: Pt(cx, 13.5),
					Color:    theme.ColorTextMuted,
				},
			},
		},
	}
}

const (
	MenuOffset     core.Points = 4
	MenuGap        core.Points = 2
	MenuItemHeight core.Points = 32
)

func MenuItemPadding(cx *core.Scope) core.Edges {
	return EdgesXY(Pt(cx, 10), Pt(cx, 4))
}

func MenuPopupStyle(cx *core.Scope) core.Style {
	return core.Style{
		MinWidth:     core.Pt(Pt(cx, 184)),
		Padding:      core.All(Pt(cx, PopoverRadius-InnerRadius)),
		CornerRadius: Pt(cx, PopoverRadius),
		Background:   theme.ColorPopover,
		BorderWidth:  1,
		BorderColor:  theme.ColorBorder,
		Color:        theme.ColorText,
		TextAlign:    core.TextAlignStart,
		FontFamily:   OverlayFontFamily(cx),
		Gap:          Pt(cx, MenuGap),
		Shadows:      []core.BoxShadow{{Offset: core.Point{Y: Pt(cx, 6)}, Blur: Pt(cx, 18), Color: NamedColor(cx, theme.RoleShadow)}},
		Transition:   TransitionPopover(),
	}
}

func MenuTriggerStyle(style core.Style) core.Style {
	if style.Cursor == core.CursorAuto {
		style.Cursor = core.CursorPointer
	}
	if style.FocusVisible == nil {
		style.FocusVisible = nsui.FocusRing(-2)
	}
	return style
}

// DropdownMenu renders a Libadwaita-styled press-triggered popover menu.
func DropdownMenu(cx *core.Scope, style core.Style, align core.Align, labelFunc func() string, testID string, trigger core.Node, items ...core.Node) base.Menu {
	return base.Menu{
		Style:          MenuTriggerStyle(style),
		Align:          align,
		Offset:         Pt(cx, MenuOffset),
		Margin:         Pt(cx, PopoverMargin),
		LabelFunc:      labelFunc,
		TestID:         testID,
		StartingStyle:  MenuEnterStyle(cx, MotionFromAbove),
		EndingStyle:    MenuExitStyle(),
		PopupStyleFunc: func() core.Style { return MenuPopupStyle(cx) },
		Trigger:        trigger,
		Children:       items,
	}
}

// ComboRow renders a GNOME HIG AdwComboRow inside a boxed list:
// a full-width press-triggered dropdown row showing the title on the left and
// the current selection plus a chevron on the right.
func ComboRow(
	cx *core.Scope,
	title func() string,
	value func() string,
	disabled func() bool,
	testID string,
	items ...core.Node,
) core.Node {
	trigger := core.View{
		StyleFunc: func() core.Style {
			st := core.Style{
				Direction:      core.Row,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifySpaceBetween,
				Width:          core.Pct(100),
				MinHeight:      core.Pt(Pt(cx, 48)),
				Padding:        FormRowPadding(cx),
				Gap:            Pt(cx, FormRowGap),
			}
			if disabled != nil && disabled() {
				st.Opacity = core.Alpha(0.5)
				st.PointerEvents = core.PointerEventsNone
			} else {
				st.Cursor = core.CursorPointer
				st.Hover = &core.Style{Background: theme.ColorHover}
				st.Active = &core.Style{Background: theme.ColorActive}
			}
			return st
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				MaxLines:    1,
				Style: core.Style{
					FontSize:   Pt(cx, 14),
					FontWeight: core.FontWeightMedium,
					Color:      theme.ColorText,
					FlexShrink: core.NoShrink,
				},
			},
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        Pt(cx, InlineGap),
					FlexShrink: core.Shrink(1),
					MinWidth:   core.Pt(0),
				},
				Children: []core.Node{
					core.Text{
						ContentFunc:   value,
						MaxLines:      1,
						EllipsizeMode: core.EllipsizeTail,
						Style: core.Style{
							FontSize:   Pt(cx, 13.5),
							Color:      theme.ColorTextMuted,
							FlexShrink: core.Shrink(1),
							MinWidth:   core.Pt(0),
						},
					},
					core.Icon{
						SVG:   lucide.ChevronDown(),
						Style: core.Style{FontSize: Pt(cx, 15), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
					},
				},
			},
		},
	}
	menu := DropdownMenu(cx, core.Style{Width: core.Pct(100)}, core.AlignEnd, title, testID, trigger, items...)
	if disabled != nil {
		open := core.NewSignal(cx, false)
		menu.Open = func() bool { return !disabled() && open.Get() }
		menu.OnOpenChange = func(v bool, _ base.Reason) {
			if disabled() {
				open.Set(false)
				return
			}
			open.Set(v)
		}
	}
	return Anchor(cx, title, menu, true)
}

// ContextMenu renders a Libadwaita-styled context menu.
func ContextMenu(cx *core.Scope, style core.Style, onOpenChange func(bool, base.Reason), trigger core.Node, items ...core.Node) base.ContextMenu {
	var consumeOutside bool
	return base.ContextMenu{
		Style:               style,
		Offset:              Pt(cx, MenuOffset),
		Margin:              Pt(cx, PopoverMargin),
		ConsumeOutsidePress: func() bool { return consumeOutside },
		OnOpenChange: func(open bool, reason base.Reason) {
			consumeOutside = open && reason == base.ReasonLongPress
			if open {
				if opened := EnvFor(cx).ContextMenuOpened; opened != nil {
					opened()
				}
				mobile.PlayHaptic(cx, mobile.HapticHeavy)
			}
			if onOpenChange != nil {
				onOpenChange(open, reason)
			}
		},
		StartingStyle:  MenuEnterStyle(cx, MotionFromAbove),
		EndingStyle:    MenuExitStyle(),
		PopupStyleFunc: func() core.Style { return MenuPopupStyle(cx) },
		Trigger:        trigger,
		Children:       items,
	}
}

// MenuRadioItem renders a radio menu item with a reactive label.
// icon may be nil when items do not need a leading glyph.
func MenuRadioItem(cx *core.Scope, icon func() *core.SVG, textFunc func() string, checked func() bool, onSelect func()) core.Node {
	return MenuCheckedItem(cx, core.RoleMenuItemRadio, icon, textFunc, checked, onSelect)
}

// MenuCheckItem renders a checkbox menu item with a reactive label.
func MenuCheckItem(cx *core.Scope, textFunc func() string, checked func() bool, onSelect func()) core.Node {
	return MenuCheckedItem(cx, core.RoleMenuItemCheckbox, nil, textFunc, checked, onSelect)
}

func MenuCheckedItem(cx *core.Scope, role core.Role, icon func() *core.SVG, textFunc func() string, checked func() bool, onSelect func()) core.Node {
	// nsui.MenuItem draws a leading check but omits Checked and Role from
	// the accessible item. Keep the check at the trailing edge here.
	check := core.Icon{
		SVG:   lucide.Check(),
		Style: core.Style{FontSize: Pt(cx, 14), Color: theme.ColorText, FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			if !checked() {
				return core.Style{Opacity: core.Alpha(0)}
			}
			return core.Style{}
		},
	}
	return base.MenuItem{
		LabelFunc: textFunc,
		OnSelect:  onSelect,
		Checked:   checked,
		Role:      role,
		Style:     MenuItemStyle(cx),
		Children:  append(MenuItemChildren(cx, icon, textFunc), check),
	}
}

func MenuItemStyle(cx *core.Scope) core.Style {
	return core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		MinHeight:    core.Pt(Pt(cx, MenuItemHeight)),
		Padding:      MenuItemPadding(cx),
		Gap:          Pt(cx, ControlGap),
		CornerRadius: Pt(cx, InnerRadius),
		Cursor:       core.CursorPointer,
		Hover:        &core.Style{Background: theme.ColorHover},
		Active:       &core.Style{Background: theme.ColorActive},
		Disabled:     &core.Style{Opacity: core.Alpha(0.5), Cursor: core.CursorDefault},
	}
}

func MenuIconStyle(cx *core.Scope, destructive bool) core.Style {
	color := theme.ColorDanger
	if !destructive {
		color = NamedColor(cx, theme.RoleTextSecondary)
	}
	return core.Style{FontSize: Pt(cx, 14), Color: color, FlexShrink: core.NoShrink}
}

// MenuItem has no style slots. Apply the scaled menu metrics to its row
// and reuse the same content when a custom control owns the action.
func menuRow(cx *core.Scope, item nsui.MenuItem, contentOnly bool) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		rendered := item.Render(cx)
		row, ok := rendered.(base.MenuItem)
		if !ok {
			return rendered
		}
		for i, child := range row.Children {
			switch part := child.(type) {
			case core.Icon:
				part.Style = MenuIconStyle(cx, item.Variant == nsui.MenuItemDanger)
				row.Children[i] = part
			case core.Text:
				part.Style.FontSize, part.Style.LineHeight = Pt(cx, 13.5), 0
				part.Style.MinWidth = core.Pt(0)
				part.EllipsizeMode = core.EllipsizeTail
				row.Children[i] = part
			}
		}
		if contentOnly {
			return core.Group(row.Children)
		}
		row.Style, row.StyleFunc = MenuItemStyle(cx), nil
		return row
	})
}

func MenuStyledChildren(cx *core.Scope, icon func() *core.SVG, textFunc func() string, destructive bool) []core.Node {
	item := nsui.MenuItem{Icon: icon, TextFunc: textFunc}
	if destructive {
		item.Variant = nsui.MenuItemDanger
	}
	return []core.Node{menuRow(cx, item, true)}
}

func MenuItemChildren(cx *core.Scope, icon func() *core.SVG, textFunc func() string) []core.Node {
	return MenuStyledChildren(cx, icon, textFunc, false)
}

func MenuDestructiveItem(cx *core.Scope, icon func() *core.SVG, textFunc func() string, onSelect func()) core.Node {
	return menuRow(cx, nsui.MenuItem{Icon: icon, TextFunc: textFunc, Variant: nsui.MenuItemDanger, OnSelect: onSelect}, false)
}

func MenuItem(cx *core.Scope, icon func() *core.SVG, textFunc func() string, onSelect func()) core.Node {
	return MenuItemDisabled(cx, icon, textFunc, nil, onSelect)
}

func MenuItemDisabled(cx *core.Scope, icon func() *core.SVG, textFunc func() string, disabled func() bool, onSelect func()) core.Node {
	return menuRow(cx, nsui.MenuItem{Icon: icon, TextFunc: textFunc, Disabled: disabled, OnSelect: onSelect}, false)
}

// Submenu renders a Libadwaita cascading submenu trigger item
// with a trailing chevron and a matching sheet Back row for touch presentations.
func Submenu(
	cx *core.Scope,
	key string,
	icon func() *core.SVG,
	textFunc func() string,
	items ...core.Node,
) core.Node {
	trigger := append(MenuItemChildren(cx, icon, textFunc), core.Icon{
		SVG:   lucide.ChevronRight(),
		Style: MenuIconStyle(cx, false),
	})
	backStyle := MenuItemStyle(cx)
	backStyle.FontWeight = core.FontWeightMedium
	return base.Submenu{
		Key:            key,
		LabelFunc:      textFunc,
		StyleFunc:      func() core.Style { return MenuItemStyle(cx) },
		PopupStyleFunc: func() core.Style { return MenuPopupStyle(cx) },
		Trigger:        core.Group(trigger),
		BackStyle:      core.Style{Width: core.Pct(100)},
		Back: core.View{
			Style:    backStyle,
			Children: MenuItemChildren(cx, lucide.ChevronLeft, func() string { return locales.CommonBack(cx) }),
		},
		Children: items,
	}
}

// MenuSplitRow places a primary menu item beside a compact secondary
// icon action separated by a subtle vertical hairline.
func MenuSplitRow(
	cx *core.Scope,
	primaryIcon func() *core.SVG,
	primaryText func() string,
	primaryDestructive bool,
	onPrimary func(),
	secondaryIcon func() *core.SVG,
	secondaryText func() string,
	secondaryDestructive bool,
	onSecondary func(),
) core.Node {
	primaryStyle := MenuItemStyle(cx)
	primaryStyle.FlexGrow = 1
	primaryStyle.FlexShrink = core.Shrink(1)
	primaryStyle.MinWidth = core.Pt(0)
	primary := base.MenuItem{
		LabelFunc: primaryText,
		OnSelect:  onPrimary,
		Style:     primaryStyle,
		Children:  MenuStyledChildren(cx, primaryIcon, primaryText, primaryDestructive),
	}
	divider := core.View{
		NoFocus: true,
		Style: core.Style{
			Width:      core.Pt(1),
			Height:     core.Pt(Pt(cx, 16)),
			Background: theme.ColorHairline,
			FlexShrink: core.NoShrink,
		},
	}
	secondary := base.MenuItem{
		LabelFunc: secondaryText,
		Tooltip:   Tooltip(secondaryText),
		OnSelect:  onSecondary,
		Style: core.Style{
			Width:          core.Pt(Pt(cx, MenuItemHeight)),
			Height:         core.Pt(Pt(cx, MenuItemHeight)),
			CornerRadius:   Pt(cx, InnerRadius),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: theme.ColorHover},
			Active:         &core.Style{Background: theme.ColorActive},
		},
		Children: []core.Node{core.Icon{SVGFunc: secondaryIcon, Style: MenuIconStyle(cx, secondaryDestructive)}},
	}
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        Pt(cx, MenuGap),
		},
		Children: []core.Node{primary, divider, secondary},
	}
}

// AnchoredMenuItem renders a menu item inside an anchored overlay menu
// that closes the given open signal before running onSelect.
func AnchoredMenuItem(cx *core.Scope, open *core.Signal[bool], icon func() *core.SVG, textFunc func() string, onSelect func()) core.Node {
	return core.View{
		Role:      core.RoleMenuItem,
		LabelFunc: textFunc,
		OnPress: func(core.PressEvent) {
			open.Set(false)
			if onSelect != nil {
				onSelect()
			}
		},
		Style:    MenuItemStyle(cx),
		Children: MenuItemChildren(cx, icon, textFunc),
	}
}

func MenuHeading(cx *core.Scope, textFunc func() string) core.Node {
	return core.Text{
		ContentFunc: textFunc,
		MaxLines:    1,
		Role:        core.RoleHeader,
		Style: core.Style{
			FontSize:   Pt(cx, 12),
			FontWeight: core.FontWeightBold,
			Color:      theme.ColorTextSecondary,
			Padding:    MenuItemPadding(cx),
		},
	}
}

func MenuSeparator(cx *core.Scope) core.Node {
	return base.MenuSeparator{
		Style: core.Style{Height: core.Pt(1), Margin: EdgesXY(Pt(cx, 8), Pt(cx, 3)), Background: nsui.ColorLine},
	}
}

// InlineError reserves a fixed-height slot so appearing errors never shift the layout.
func InlineError(cx *core.Scope, errMsg *core.Signal[string]) core.Node {
	return core.View{
		Style: core.Style{
			MinHeight:      core.Pt(Pt(cx, 20)),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.Show{
				When: func() bool { return errMsg.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: errMsg.Get,
						Style: core.Style{
							FontSize:  Pt(cx, 12.5),
							Color:     theme.ColorDanger,
							TextAlign: core.TextAlignCenter,
						},
					}
				},
			},
		},
	}
}

const (
	adwSwitchWidth  core.Points = 46
	adwSwitchHeight core.Points = 26
	adwSwitchPad    core.Points = 3
	adwSwitchKnob   core.Points = adwSwitchHeight - 2*adwSwitchPad
	adwSwitchTravel core.Points = adwSwitchWidth - 2*adwSwitchPad - adwSwitchKnob
)

// SwitchLook owns the animation. Keep Crychic's scaled track, circular thumb
// and hit target even where nsui.Switch would use a system control.
func Switch(cx *core.Scope, label func() string, checked, disabled func() bool, onChange func(bool)) core.Node {
	if checked == nil {
		checked = func() bool { return false }
	}
	look := nsui.NewSwitchLook(cx, checked, nsui.SizeLarge)
	track := core.NewMemoFunc(cx, look.Track, nil)
	return base.Switch{
		LabelFunc: label,
		Checked:   checked,
		Disabled:  disabled,
		HitSlop:   core.All(Pt(cx, 6)),
		OnChange: func(value bool) {
			if onChange != nil {
				mobile.PlayHaptic(cx, mobile.HapticSelection)
				onChange(value)
			}
		},
		Style: core.Style{
			FlexShrink:   core.NoShrink,
			CornerRadius: Pt(cx, adwSwitchHeight/2),
			FocusVisible: &core.Style{OutlineWidth: Pt(cx, 2), OutlineColor: core.ColorFocus, OutlineOffset: Pt(cx, 2)},
			Cursor:       core.CursorPointer,
			Hover:        &core.Style{Opacity: core.Alpha(0.92)},
			Active:       &core.Style{Opacity: core.Alpha(0.85)},
			Disabled:     &core.Style{Opacity: core.Alpha(0.5), Cursor: core.CursorDefault},
		},
		TrackStyleFunc: func() core.Style {
			style := track.Get()
			style.Width, style.Height = core.Pt(Pt(cx, adwSwitchWidth)), core.Pt(Pt(cx, adwSwitchHeight))
			style.CornerRadius, style.Padding = Pt(cx, adwSwitchHeight/2), core.All(Pt(cx, adwSwitchPad))
			style.Disabled = nil // The whole control already dims.
			return style
		},
		ThumbStyleFunc: func() core.Style {
			rail, thumb := track.Get(), look.Thumb()
			// Scale the capsule's actual travel, including its insets, to the circle's.
			width, _ := rail.Width.Points()
			knob, _ := thumb.Width.Points()
			travel := width - rail.Padding.Left - rail.Padding.Right - knob
			x := core.Mul(thumb.Animated.TranslateX, core.Constant(Pt(cx, adwSwitchTravel)/travel))
			thumb.Width, thumb.Height = core.Pt(Pt(cx, adwSwitchKnob)), core.Pt(Pt(cx, adwSwitchKnob))
			thumb.CornerRadius = Pt(cx, adwSwitchKnob/2)
			if checked() {
				thumb.Background = theme.ColorOnAccent
			}
			thumb.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: Pt(cx, 3), Color: NamedColor(cx, theme.RoleShadow)}}
			thumb.Animated = &core.AnimatedStyle{TranslateX: x}
			return thumb
		},
	}
}

// SwitchRow renders a GNOME HIG AdwSwitchRow inside a boxed list.
func SwitchRow(cx *core.Scope, title, subtitle func() string, checked, disabled func() bool, onChange func(bool)) core.Node {
	return ActionRow(cx, title, subtitle, Switch(cx, title, checked, disabled, onChange), nil)
}

// InlineBadgeStyle keeps hidden badges mounted so recycled list cells toggle
// them instead of rebuilding them.
func InlineBadgeStyle(visible bool) core.Style {
	st := core.Style{
		AlignSelf:      core.AlignCenter,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		FlexShrink:     core.NoShrink,
	}
	if !visible {
		st.Display = core.DisplayNone
	}
	return st
}

// MutedBadge renders a compact monochrome muted-message icon for members
// below the room's message send threshold.
func MutedBadge(cx *core.Scope, mutedFn func() bool) core.Node {
	mutedLabel := func() string { return locales.RoleMuted(cx) }
	return core.View{
		LabelFunc: mutedLabel,
		Tooltip:   Tooltip(mutedLabel),
		StyleFunc: func() core.Style { return InlineBadgeStyle(mutedFn()) },
		Children: []core.Node{
			core.Icon{
				SVG: lucide.MessageSquareOff(),
				Style: core.Style{
					FontSize:   Pt(cx, 12),
					Color:      theme.ColorTextSubtle,
					FlexShrink: core.NoShrink,
				},
			},
		},
	}
}

func WithTestID(n core.Node, testID string) core.Node {
	switch v := n.(type) {
	case core.View:
		v.TestID = testID
		return v
	case base.Button:
		v.TestID = testID
		return v
	case base.RadioGroup:
		v.TestID = testID
		return v
	case toggleTrack:
		v.TestID = testID
		return v
	case nsui.FormSection:
		v.TestID = testID
		return v
	case base.ContextMenu:
		v.TestID = testID
		return v
	case nsui.Button:
		v.TestID = testID
		return v
	case core.Show:
		v.Then, v.Else = scopedTestID(v.Then, testID), scopedTestID(v.Else, testID)
		return v
	}
	return n
}

func scopedTestID(build func(*core.Scope) core.Node, testID string) func(*core.Scope) core.Node {
	if build == nil {
		return nil
	}
	return func(cx *core.Scope) core.Node { return WithTestID(build(cx), testID) }
}

// EntrySaveSuffix is the trailing save button of an entry row. It shows a
// spinner while saving and appears only when the entry has unsaved changes.
func EntrySaveSuffix(cx *core.Scope, testID string, hasChanges, saving func() bool, onSave func()) core.Node {
	return RowTrailingIcon(cx, core.Show{
		When: saving,
		Then: RowSpinner,
		Else: func(*core.Scope) core.Node {
			return core.Show{
				When: hasChanges,
				Then: func(cx *core.Scope) core.Node {
					return WithTestID(IconButton(cx, lucide.Check, func() string { return locales.DetailsSaveChanges(cx) }, nil, onSave), testID)
				},
			}
		},
	})
}

func SearchField(barCx *core.Scope, query *core.Signal[string], label, placeholder func() string, autofocus bool, onSubmit func(), setQuery func(string), padding core.Edges) core.Node {
	colors := nsui.ColorsOf(barCx)
	focused := core.NewSignal(barCx, false)
	inputRef := new(core.Ref)
	clearBtn := core.Show{
		When: func() bool { return query.Get() != "" },
		Then: func(cx *core.Scope) core.Node {
			return base.Button{
				LabelFunc: func() string { return locales.PickerClearFilter(barCx) },
				Style: core.Style{
					Width:          core.Pt(Pt(cx, 20)),
					Height:         core.Pt(Pt(cx, 20)),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					CornerRadius:   Pt(cx, InnerRadius),
					FlexShrink:     core.NoShrink,
					Cursor:         core.CursorPointer,
				},
				StyleFunc: func() core.Style {
					return core.Style{
						Hover:        &core.Style{Background: colors.Hover()},
						Active:       &core.Style{Background: colors.Pressed()},
						FocusVisible: nsui.FocusRing(-1),
					}
				},
				OnPress:  func(core.PressEvent) { setQuery("") },
				Children: []core.Node{core.Icon{SVG: lucide.X(), StyleFunc: func() core.Style { return core.Style{FontSize: Pt(cx, 13), Color: colors.Muted()} }}},
			}
		},
	}
	searchInput := core.Input{
		Ref:             inputRef,
		AutoFocus:       autofocus,
		Value:           query.Get,
		PlaceholderFunc: placeholder,
		LabelFunc:       label,
		SubmitBehavior:  core.SubmitBehaviorSubmit,
		OnChange:        setQuery,
		OnSubmit: func(string) {
			if onSubmit != nil {
				onSubmit()
			}
		},
	}
	searchInput.OnFocus = func() { focused.Set(true) }
	searchInput.OnBlur = func() { focused.Set(false) }
	searchInput.Style = nsui.TypeBody.Merge(core.Style{
		FlexGrow:    1,
		FlexShrink:  core.Shrink(1),
		MinWidth:    core.Pt(0),
		Padding:     core.All(0),
		BorderWidth: 0,
		Background:  core.Transparent,
	})
	searchInput.StyleFunc = func() core.Style {
		return core.Style{
			Color:            colors.Text(),
			PlaceholderColor: colors.Faint(),
			CaretColor:       colors.Accent(),
			SelectionColor:   colors.Now().Selection,
		}
	}
	return TextInputMenu(barCx, TextInputMenuOptions{
		Ref:   inputRef,
		Style: core.Style{FlexShrink: core.NoShrink},
	}, core.View{
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          Pt(barCx, InlineGap),
			Height:       core.Pt(Pt(barCx, nsui.ButtonHeight+4)),
			Margin:       padding,
			Padding:      core.Symmetric(0, Pt(barCx, 8)),
			CornerRadius: Pt(barCx, nsui.RadiusControl),
			BorderWidth:  1,
			FlexShrink:   core.NoShrink,
			Transition: core.Transition{
				Duration:   MotionMicro,
				Easing:     core.EaseOut,
				Properties: core.TransitionBackground | core.TransitionBorder,
			},
		},
		StyleFunc: func() core.Style {
			st := core.Style{
				Background:  colors.Field(),
				BorderColor: colors.FieldBorder(),
				FocusWithin: &core.Style{BorderColor: colors.Accent()},
			}
			if !focused.Get() {
				st.Hover = &core.Style{BorderColor: nsui.Mix(colors.FieldBorder(), colors.Text(), 0.25)}
			}
			return st
		},
		Children: []core.Node{
			core.Icon{SVG: lucide.Search(), StyleFunc: func() core.Style { return core.Style{FontSize: Pt(barCx, 14), Color: colors.Muted()} }},
			searchInput,
			clearBtn,
		},
	})
}

const TouchDragHoldDelay = 400 * time.Millisecond

// DragActivation requires a long press before dragging on mobile/touch so
// direct finger movement scrolls or swipes instead of starting a reorder drag.
func DragActivation(cx *core.Scope) dragdrop.Activation {
	if IsMobilePlatform(cx) {
		return dragdrop.AfterLongPress
	}
	return dragdrop.AfterMove
}
