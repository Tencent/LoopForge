package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestProbeFlagsAndDrain(t *testing.T) {
	for key, value := range map[string]string{"ENDPOINT": "http://127.0.0.1:1", "BUCKET": "qa-test", "REGION": "us-east-1", "ACCESS_KEY": "test", "SECRET_KEY": "example-only", "CREDENTIALS_FILE": "", "MODE": "write", "STYLE": "path", "MIN_BYTES": "1", "PREFIX": "qa"} {
		t.Setenv("AGENTFLOW_S3_"+key, value)
	}
	var out bytes.Buffer
	if err := run(context.Background(), []string{"-scope", "probe"}, &out); err != nil || !strings.Contains(out.String(), "network=skipped") {
		t.Fatal(err, out.String())
	}
	for _, extra := range [][]string{{"-id", "a"}, {"-owner", "1"}, {"-run", "a"}, {"-action", "restore"}, {"unwanted"}} {
		if err := run(t.Context(), append([]string{"-scope", "probe"}, extra...), &out); err == nil {
			t.Fatal(extra)
		}
	}
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	if err := run(t.Context(), []string{"-scope", "probe", "-apply"}, &out); err == nil || !strings.Contains(err.Error(), "drain") {
		t.Fatal(err)
	}
}
