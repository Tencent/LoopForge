package domain

import "testing"

func TestQoderChinaRequiresNewRunner(t *testing.T) {
	if (Runner{RunnerVersion: "0.13.2"}).SupportsQoderChina() {
		t.Fatal("old runners cannot route China-site credentials safely")
	}
	if !(Runner{RunnerVersion: RunnerVersionQoderChina}).SupportsQoderChina() {
		t.Fatal("updated runner should support Qoder China")
	}
}
