package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTallyLiveSyncDeploymentOptIn(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("TALLY_LIVE_SYNC_ENABLED", "")
	require.NoError(t, os.Unsetenv("TALLY_LIVE_SYNC_ENABLED"))
	for _, tc := range []struct {
		name  string
		value string
		want  bool
	}{
		{name: "unset"},
		{name: "false", value: "false"},
		{name: "unrecognized", value: "enabled"},
		{name: "enabled", value: "true", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "unset" {
				t.Setenv("TALLY_LIVE_SYNC_ENABLED", tc.value)
			}
			cfg, err := Load()
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.TallyLiveSyncEnabled)
		})
	}
}
