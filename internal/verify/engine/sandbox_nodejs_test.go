package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A JS suite whose declared command is a checkout script (scripts/test-ui.sh)
// must still be able to name the operator's npm cache. toolEnv used to refuse
// every program inside the run directory, so {toolenv:NPM_CONFIG_CACHE} was a
// ClassDefect for script-driven JS suites and the sandbox could never mount
// the cache that npm ci --offline needs.
//
// The fix: when the declared program resolves inside the checkout, it is not
// the toolchain — but the cache path is still the operator's default, derived
// from the operator's home, never from checkout code. The answer must come
// from operatorHome(), not from executing the script.
func TestSandboxExtrasJsScriptMountsNpmCache(t *testing.T) {
	root := sandboxTestRoot(t)
	runDir := filepath.Join(root, "run")
	home := filepath.Join(root, "home")
	cache := filepath.Join(home, ".npm")
	scripts := filepath.Join(runDir, "scripts")
	for _, dir := range []string{runDir, home, cache, scripts} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("NPM_CONFIG_CACHE", "")

	tool := filepath.Join(scripts, "test-ui.sh")
	marker := filepath.Join(runDir, "executed-marker")
	// The script writes a marker on ANY invocation: the safety property is
	// that toolEnv never executes checkout code to learn a cache path, so the
	// marker must stay absent after SandboxExtras (cold review F4).
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nprintf executed > "+marker+"\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	ctx := &Ctx{Languages: []Language{{
		Name:            "typescript",
		TestCommand:     "scripts/test-ui.sh",
		SandboxReadOnly: []string{"{toolenv:NPM_CONFIG_CACHE}"},
		SandboxEnv:      map[string]string{"NPM_CONFIG_CACHE": "{toolenv:NPM_CONFIG_CACHE}"},
		Requires:        []string{"node", "npm"},
	}}}

	mounts, _, env, abort := ctx.SandboxExtras(runDir, tool)
	if abort != nil {
		t.Fatalf("JS script profile refused: class=%s reason=%s", abort.Class, abort.Reason)
	}
	if len(mounts) != 1 || mounts[0] != [2]string{cache, cache} {
		t.Fatalf("mounts = %v, want %v", mountPaths(mounts), []string{cache + "->" + cache})
	}
	if !strings.Contains(strings.Join(env, "\n"), "NPM_CONFIG_CACHE="+cache) {
		t.Fatalf("env = %v, want NPM_CONFIG_CACHE=%s", env, cache)
	}
	// The checkout script must never have run on the host: toolEnv answers
	// from operator state, it does not execute the declared program.
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("the checkout script was executed on the host (marker stat err = %v)", err)
	}
}

// The npm default must respect an operator-configured cache: npm_config_cache
// in the verifier's environment wins over ~/.npm, and a profile must not
// override it by composing a home path. The value is still only mounted when
// it passes refuseUnsafeMount (toolchainNamed), so a host layout that puts the
// cache in a sensitive tree stays refused.
func TestToolEnvNpmCachePrefersOperatorEnv(t *testing.T) {
	root := sandboxTestRoot(t)
	home := filepath.Join(root, "home")
	custom := filepath.Join(home, "custom-npm-cache")
	for _, dir := range []string{home, custom} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("NPM_CONFIG_CACHE", custom)

	got := jsDefaultToolEnv("npm", "NPM_CONFIG_CACHE")
	if got != custom {
		t.Fatalf("jsDefaultToolEnv = %q, want operator env %q", got, custom)
	}
	got = jsDefaultToolEnv("node", "NPM_CONFIG_CACHE")
	if got != custom {
		t.Fatalf("jsDefaultToolEnv(node) = %q, want %q", got, custom)
	}
	if other := jsDefaultToolEnv("npm", "SOME_OTHER_VAR"); other != "" {
		t.Fatalf("jsDefaultToolEnv for an undeclared name = %q, want empty", other)
	}
	// The program name does not gate the answer: a checkout script that names
	// the npm cache gets the operator's cache too (security review LOW —
	// the answer is operator state, never checkout-controlled), but it gets
	// nothing else.
	if got := jsDefaultToolEnv("test-ui.sh", "NPM_CONFIG_CACHE"); got != custom {
		t.Fatalf("jsDefaultToolEnv(script) = %q, want %q", got, custom)
	}
	if got := jsDefaultToolEnv("fixturetool", "NPM_CONFIG_CACHE"); got != custom {
		t.Fatalf("jsDefaultToolEnv(unrelated) = %q, want %q", got, custom)
	}
	// A non-absolute operator setting is the host's layout, not a defect: the
	// default answers instead of a relative path reaching the mount judge.
	t.Setenv("NPM_CONFIG_CACHE", "~/.npm")
	if got := jsDefaultToolEnv("npm", "NPM_CONFIG_CACHE"); got != filepath.Join(home, ".npm") {
		t.Fatalf("jsDefaultToolEnv with a tilde setting = %q, want the default %q", got, filepath.Join(home, ".npm"))
	}
}

// The standard node profile (test_command "npm test") takes branch (b): the
// program is the operator's npm, which has no `env` subcommand and answers
// `Unknown command: "env"` (npm 9.2.0). The fallback must fire there too —
// a fixture named npm reproduces npm's exact answer so the branch cannot
// silently die again (cold/consequence review F1).
func TestSandboxExtrasNpmWithoutEnvSubcommandMountsTheCache(t *testing.T) {
	root := sandboxTestRoot(t)
	runDir := filepath.Join(root, "run")
	home := filepath.Join(root, "home")
	cache := filepath.Join(home, ".npm")
	binDir := filepath.Join(root, "bin")
	for _, dir := range []string{runDir, home, cache, binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("NPM_CONFIG_CACHE", "")

	tool := filepath.Join(binDir, "npm")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nprintf 'Unknown command: \"env\"\\n'\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write npm fixture: %v", err)
	}

	ctx := &Ctx{Languages: []Language{{
		Name:            "node",
		TestCommand:     "npm test",
		SandboxReadOnly: []string{"{toolenv:NPM_CONFIG_CACHE}"},
		SandboxEnv:      map[string]string{"NPM_CONFIG_CACHE": "{toolenv:NPM_CONFIG_CACHE}"},
		Requires:        []string{"node", "npm"},
	}}}

	mounts, _, env, abort := ctx.SandboxExtras(runDir, "npm")
	if abort != nil {
		t.Fatalf("npm profile refused: class=%s reason=%s", abort.Class, abort.Reason)
	}
	if len(mounts) != 1 || mounts[0] != [2]string{cache, cache} {
		t.Fatalf("mounts = %v, want %v", mountPaths(mounts), []string{cache + "->" + cache})
	}
	if !strings.Contains(strings.Join(env, "\n"), "NPM_CONFIG_CACHE="+cache) {
		t.Fatalf("env = %v, want NPM_CONFIG_CACHE=%s", env, cache)
	}
}
