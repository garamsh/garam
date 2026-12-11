package main

import "testing"

func TestWindowStopsShrinkingWhereSettingsStillFits(t *testing.T) {
	got := windowOptions()

	if got.MinWidth != 900 || got.MinHeight != 600 {
		t.Errorf("minimum size = %dx%d, want 900x600", got.MinWidth, got.MinHeight)
	}
	if got.Width < got.MinWidth || got.Height < got.MinHeight {
		t.Errorf("opens at %dx%d, under its minimum %dx%d",
			got.Width, got.Height, got.MinWidth, got.MinHeight)
	}
}
