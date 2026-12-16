package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The full chain toolenv -> mount -> run env (CHIEF-UX 32, silent-bob H1 /
// reviewer C1): when a profile mounts {toolenv:CARGO_HOME}, the run must
// also SEE CARGO_HOME, or the rustup shim cannot choose a toolchain under
// HOME=<checkout> and an honest green report is refuted for a host reason.
// The export goes through SandboxExtras into TestEnvWith, exactly as the
// runner composes them.
func TestSandboxExtrasExportsMountedToolenvAsRunEnv(t *testing.T) {
	root := sandboxTestRoot(t)
	runDir := filepath.Join(root, "run")
	home := filepath.Join(root, "home")
	cargoHome := filepath.Join(home, ".cargo")
	binDir := filepath.Join(root, "bin")
	for _, dir := range []string{runDir, cargoHome, binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	tool := filepath.Join(binDir, "fixturetool")
	script := "#!/bin/sh\nif [ \"$1\" = env ] && [ \"$2\" = CARGO_HOME ]; then printf '%s\\n' \"$FIXTURE_CARGO_HOME\"; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatalf("write tool: %v", err)
	}
	t.Setenv("FIXTURE_CARGO_HOME", cargoHome)

	ctx := &Ctx{Languages: profileFor(tool, []string{"{toolenv:CARGO_HOME}"}, nil)}
	mounts, _, extraEnv, abort := ctx.SandboxExtras(runDir, tool)
	if abort != nil {
		t.Fatalf("mounted toolenv was refused: %s", abort.Reason)
	}
	if len(mounts) != 1 || mounts[0] != [2]string{cargoHome, cargoHome} {
		t.Fatalf("mounts = %v, want the cargo home mounted", mountPaths(mounts))
	}
	want := "CARGO_HOME=" + cargoHome
	found := false
	for _, entry := range extraEnv {
		if entry == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("SandboxExtras env = %v, want %s exported for the mounted root", extraEnv, want)
	}

	// The runner's composition: the exported variable reaches the child,
	// and the sandbox's own HOME/PATH guarantees stay untouched.
	childEnv := TestEnvWith(runDir, extraEnv)
	joined := "\n" + strings.Join(childEnv, "\n") + "\n"
	if !strings.Contains(joined, "\n"+want+"\n") {
		t.Fatalf("child env = %v, want %s", childEnv, want)
	}
	if !strings.Contains(joined, "\nHOME="+runDir+"\n") {
		t.Fatalf("child env = %v, want HOME=<checkout> preserved", childEnv)
	}
}

// A suffixed declaration ({toolenv:CARGO_HOME}/bin) mounts a subdirectory;
// it is not itself the variable, so nothing is exported. Only the exact
// {toolenv:NAME} form names run environment.
func TestSandboxExtrasDoesNotExportSuffixedToolenv(t *testing.T) {
	root := sandboxTestRoot(t)
	runDir := filepath.Join(root, "run")
	home := filepath.Join(root, "home")
	bin := filepath.Join(home, ".cargo", "bin")
	binDir := filepath.Join(root, "bin")
	for _, dir := range []string{runDir, bin, binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	tool := filepath.Join(binDir, "fixturetool")
	script := "#!/bin/sh\nif [ \"$1\" = env ] && [ \"$2\" = CARGO_HOME ]; then printf '%s\\n' \"$FIXTURE_CARGO_HOME\"; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatalf("write tool: %v", err)
	}
	t.Setenv("FIXTURE_CARGO_HOME", filepath.Join(home, ".cargo"))

	ctx := &Ctx{Languages: profileFor(tool, []string{"{toolenv:CARGO_HOME}/bin"}, nil)}
	mounts, _, extraEnv, abort := ctx.SandboxExtras(runDir, tool)
	if abort != nil {
		t.Fatalf("suffixed mount was refused: %s", abort.Reason)
	}
	if len(mounts) != 1 {
		t.Fatalf("mounts = %v, want the bin directory mounted", mountPaths(mounts))
	}
	for _, entry := range extraEnv {
		if strings.HasPrefix(entry, "CARGO_HOME=") {
			t.Fatalf("suffixed toolenv exported %q; only the exact declaration may", entry)
		}
	}
}
