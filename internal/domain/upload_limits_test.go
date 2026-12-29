package domain

import "testing"

func TestEnvPositiveInt64(t *testing.T) {
	const key = "AGENTFLOW_TEST_UPLOAD_LIMIT"
	const fallback int64 = 10 << 20

	t.Setenv(key, "")
	if got := EnvPositiveInt64(key, fallback); got != fallback {
		t.Fatalf("empty env = %d, want %d", got, fallback)
	}

	for _, bad := range []string{"0", "-1", "abc", "12.5"} {
		t.Setenv(key, bad)
		if got := EnvPositiveInt64(key, fallback); got != fallback {
			t.Fatalf("invalid env %q = %d, want %d", bad, got, fallback)
		}
	}

	t.Setenv(key, " 20971520 ")
	if got := EnvPositiveInt64(key, fallback); got != 20971520 {
		t.Fatalf("valid env = %d, want 20971520", got)
	}
}
