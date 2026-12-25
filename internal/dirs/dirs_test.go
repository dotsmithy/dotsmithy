package dirs

import "testing"

func TestDirs(t *testing.T) {
	cases := []struct {
		variable string
		dir      func() (string, error)
		xdg      string
		fallback string
	}{
		{"XDG_CONFIG_HOME", Config, "/x/dotsmithy", "/h/.config/dotsmithy"},
		{"XDG_STATE_HOME", State, "/x/dotsmithy", "/h/.local/state/dotsmithy"},
		{"XDG_DATA_HOME", Data, "/x/dotsmithy", "/h/.local/share/dotsmithy"},
		{"XDG_CONFIG_HOME", LegacyConfig, "/x/dots", "/h/.config/dots"},
		{"XDG_DATA_HOME", LegacyData, "/x/dots", "/h/.local/share/dots"},
	}
	t.Setenv("HOME", "/h")
	for _, tc := range cases {
		for value, want := range map[string]string{"/x": tc.xdg, "": tc.fallback} {
			t.Setenv(tc.variable, value)
			if got, err := tc.dir(); err != nil || got != want {
				t.Errorf("con %s=%q: tengo %q (%v), quiero %q", tc.variable, value, got, err, want)
			}
		}
	}
}
