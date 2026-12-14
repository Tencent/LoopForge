package web

import (
	"os/exec"
	"testing"
)

func TestEvolutionMaintenance(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "evolution_maintenance_test.js").CombinedOutput(); err != nil {
		t.Fatalf("evolution maintenance: %v\n%s", err, out)
	}
}
