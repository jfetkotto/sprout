package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/jfetkotto/sprout/internal/config"
)

type styles struct {
	instance, module, block, param lipgloss.Style
	selected, match                lipgloss.Style
	status, statusErr, statusWarn  lipgloss.Style
	border, guide, label, title    lipgloss.Style
	errText                        lipgloss.Style
	macro, unresolved              lipgloss.Style

	treeTrunk, treeLeaf, treeShade, treeGround color.Color
	skySun, skyRays, skyBird, skyCloud         color.Color
}

func newStyles(t config.Theme, sc config.SceneColours) styles {
	c := lipgloss.Color
	fg := func(s string) lipgloss.Style { return lipgloss.NewStyle().Foreground(c(s)) }
	status := lipgloss.NewStyle().Foreground(c(t.StatusFG)).Background(c(t.StatusBG))
	return styles{
		instance:   fg(t.Instance),
		module:     fg(t.Module),
		block:      fg(t.Block),
		param:      fg(t.Param),
		selected:   lipgloss.NewStyle().Foreground(c(t.SelectedFG)).Background(c(t.SelectedBG)).Bold(true),
		match:      fg(t.Match).Bold(true).Underline(true),
		status:     status,
		statusErr:  status.Foreground(c(t.Error)),
		statusWarn: status.Foreground(c(t.Warning)),
		border:     fg(t.Border),
		guide:      fg(t.Guide),
		label:      fg(t.Label),
		title:      fg(t.Instance).Bold(true),
		errText:    fg(t.Error),
		macro:      fg(t.Macro),
		unresolved: fg(t.Unresolved),
		treeTrunk:  c(sc.TreeTrunk),
		treeLeaf:   c(sc.TreeLeaf),
		treeShade:  c(sc.TreeShade),
		treeGround: c(sc.TreeGround),
		skySun:     c(sc.SkySun),
		skyRays:    c(sc.SkyRays),
		skyBird:    c(sc.SkyBird),
		skyCloud:   c(sc.SkyCloud),
	}
}
