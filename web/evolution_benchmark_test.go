package web

import (
	"os/exec"
	"testing"
)

func TestEvolutionBenchmark(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "evolution_benchmark_test.js").CombinedOutput(); err != nil {
		t.Fatalf("evolution benchmark: %v\n%s", err, out)
	}
}
