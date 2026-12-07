// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import "testing"

func TestAppPath(t *testing.T) {
	cases := map[string]string{
		"SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify": `shell:AppsFolder\SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify`,
		`C:\Programme\OBS\obs64.exe`:                   `C:\Programme\OBS\obs64.exe`,
		`shell:AppsFolder\X!Y`:                         `shell:AppsFolder\X!Y`,
		"Microsoft.Windows.Explorer":                   `shell:AppsFolder\Microsoft.Windows.Explorer`,
	}
	for in, want := range cases {
		if got := AppPath(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
