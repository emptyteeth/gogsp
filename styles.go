package main

import s "github.com/egoist/mygo/style"

var (
	configPage   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(12))
	promptPage   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(14))
	titleStyle   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionTitle = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
	muted        = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	mutedSmall   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	hint         = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	card         = s.Of(s.Padding(12), s.Gap(10), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	rowStyle     = s.Of(s.Gap(12), s.Align(s.Center))
)
