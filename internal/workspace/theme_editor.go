package workspace

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

type themeDraft struct {
	base, value config.TerminalTheme
}

// A settings window holds independent edit buffers for light and dark. The
// library is staged separately from either active terminal theme.
type themeEditor struct {
	dark    *core.Signal[bool]
	edits   *core.Signal[[2]themeDraft]
	library *core.Signal[[]config.TerminalTheme]
	saved   *core.Signal[[]config.TerminalTheme]
}

func newThemeEditor(cx *core.Scope, dark bool, library []config.TerminalTheme) *themeEditor {
	saved := slices.Clone(library)
	return &themeEditor{
		dark:    core.NewSignal(cx, dark),
		edits:   core.NewSignal(cx, [2]themeDraft{}),
		library: core.NewSignalFunc(cx, saved, slices.Equal),
		saved:   core.NewSignalFunc(cx, saved, slices.Equal),
	}
}

func themeIndex(dark bool) int {
	if dark {
		return 1
	}
	return 0
}

func (p *preferences) theme(dark bool) *config.TerminalTheme {
	if dark {
		return &p.darkTheme
	}
	return &p.lightTheme
}

func (e *themeEditor) current(p preferences, dark bool) config.TerminalTheme {
	if edit := e.edits.Get()[themeIndex(dark)]; edit.base.Name != "" {
		return edit.value
	}
	return *p.theme(dark)
}

func (e *themeEditor) edit(p preferences, dark bool, change func(*config.TerminalTheme)) {
	i := themeIndex(dark)
	e.edits.Update(func(edits [2]themeDraft) [2]themeDraft {
		before := edits[i].value
		if edits[i].base.Name == "" {
			before = *p.theme(dark)
			edits[i] = themeDraft{base: before, value: before}
		}
		change(&edits[i].value)
		if edits[i].value == edits[i].base {
			edits[i] = themeDraft{}
		} else if before == edits[i].base && before.Name == edits[i].value.Name && isPreset(before, dark) && !slices.Contains(e.library.GetUntracked(), before) {
			// Changing a built-in starts a named copy, never edits the preset.
			names := e.library.GetUntracked()
			if other := edits[1-i].value; other.Name != "" {
				names = append(slices.Clone(names), other)
			}
			edits[i].value.Name = freeThemeName(names, before.Name, "副本")
		}
		return edits
	})
}

func (e *themeEditor) dirty() bool {
	return e.edits.Get() != [2]themeDraft{} || !slices.Equal(e.library.Get(), e.saved.Get())
}

func (e *themeEditor) reset() {
	e.edits.Set([2]themeDraft{})
	e.library.Set(e.saved.GetUntracked())
}

func (e *themeEditor) applied(library []config.TerminalTheme) {
	e.saved.Set(slices.Clone(library))
	e.reset()
}

func (e *themeEditor) prepare(p preferences) (preferences, []config.TerminalTheme, error) {
	library := e.library.GetUntracked()
	for i, edit := range e.edits.GetUntracked() {
		if edit.base.Name == "" {
			continue
		}
		theme, next, err := saveThemeDraft(library, edit)
		if err != nil {
			return p, nil, fmt.Errorf("%s主题：%w", []string{"浅色", "深色"}[i], err)
		}
		*p.theme(i == 1), library = theme, next
	}
	return p, library, nil
}

// Picking a different active theme does not throw away work: valid edits
// become a staged library entry, and invalid edits stay open for correction.
func (e *themeEditor) selectTheme(d draftSettings, dark bool, t config.TerminalTheme) error {
	i := themeIndex(dark)
	edits := e.edits.GetUntracked()
	if edit := edits[i]; edit.base.Name != "" {
		_, library, err := saveThemeDraft(e.library.GetUntracked(), edit)
		if err != nil {
			return err
		}
		e.library.Set(library)
		edits[i] = themeDraft{}
		e.edits.Set(edits)
	}
	d.edit(func(p *preferences) { *p.theme(dark) = t })
	return nil
}

func (e *themeEditor) importTheme(d draftSettings, dark bool, t config.TerminalTheme) (config.TerminalTheme, error) {
	library := e.library.GetUntracked()
	i := themeIndex(dark)
	edits := e.edits.GetUntracked()
	if edits[i].base.Name != "" {
		var err error
		_, library, err = saveThemeDraft(library, edits[i])
		if err != nil {
			return t, err
		}
	}
	if pos := themeByName(library, t.Name); pos >= 0 && library[pos] != t {
		t.Name = freeThemeName(library, t.Name, "导入")
	}
	_, library, err := saveThemeDraft(library, themeDraft{value: t})
	if err != nil {
		return t, err
	}
	edits[i] = themeDraft{}
	e.library.Set(library)
	e.edits.Set(edits)
	d.edit(func(p *preferences) { *p.theme(dark) = t })
	return t, nil
}

func saveThemeDraft(library []config.TerminalTheme, draft themeDraft) (config.TerminalTheme, []config.TerminalTheme, error) {
	t := draft.value
	if err := t.Validate(); err != nil {
		return t, nil, err
	}
	pos := themeByName(library, t.Name)
	if pos < 0 {
		return t, append(slices.Clone(library), t), nil
	}
	if library[pos] == t {
		return t, library, nil
	}
	if library[pos] != draft.base {
		return t, nil, fmt.Errorf("终端主题名称重复：%s", t.Name)
	}
	next := slices.Clone(library)
	next[pos] = t
	return t, next, nil
}

func isPreset(t config.TerminalTheme, dark bool) bool {
	return slices.Contains(config.ThemePresets(dark), t)
}

func themeByName(library []config.TerminalTheme, name string) int {
	return slices.IndexFunc(library, func(t config.TerminalTheme) bool {
		return strings.TrimSpace(t.Name) == strings.TrimSpace(name)
	})
}

func freeThemeName(library []config.TerminalTheme, name, label string) string {
	for i := 1; ; i++ {
		suffix := " " + label
		if i > 1 {
			suffix += fmt.Sprintf(" %d", i)
		}
		// Match the configuration's byte limit without cutting a UTF-8 rune.
		stem := strings.TrimSpace(name)
		for len(stem)+len(suffix) > 160 {
			_, size := utf8.DecodeLastRuneInString(stem)
			stem = stem[:len(stem)-size]
		}
		if next := stem + suffix; themeByName(library, next) < 0 {
			return next
		}
	}
}
