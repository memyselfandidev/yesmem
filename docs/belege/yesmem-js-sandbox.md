# yesmem-js-sandbox — verify-claims: JS-Suites ohne Netz/Cache nicht nachfahrbar (exit 77)

Karte 1930146348762400645 (deskmem-Board, Backlog). Branch `yesloop/yesmem-js-sandbox`, Basis de08a7c.

## Befund (14.12.2026, reproduziert 16.12.2026)

`yesmem verify-claims` fährt `scripts/test-ui.sh` im bwrap-Sandbox (`--unshare-net`, tmpfs-HOME ohne npm-Cache). Der Proof-Klon ist frisch: `node_modules` ist gitignored und fehlt, `npm ci` ohne Netz schlägt fehl → Exit 77 („nicht nachfahrbar“). `tests_green` wird dadurch refuted/blocked, obwohl die Suite lokal grün ist.

Reproduktion (deskmem-Klon in `.yesmem/tmp/repro/clone`, Sandbox wie `SandboxPrefix`):

```
== RED: sandbox ohne npm cache ==
ok 134 - index.html hat kein src ohne Anfuehrungszeichen
test-ui: node_modules fehlt und npm ci ist nicht moeglich (kein Netz/Cache).
test-ui: In dieser Umgebung ist der TypeScript-Claim NICHT nachfahrbar.
```

(Exit 77 aus `scripts/test-ui.sh`; der Verifier wertet 77 in `internal/verify/claimtypes/tests.go` als ClassEnvironment — Abfederung, keine Lösung.)

## Warum der naheliegende Profil-Eintrag scheiterte

Der gescheiterte Versuch vom 14.12. (`{toolenv:NPM_CONFIG_CACHE}` im deskmem-Profil) meldete ClassDefect: `toolEnv` löst das Programm über `ResolveProgramHost(dir, tool)` auf; `scripts/test-ui.sh` sitzt im Checkout, und Programme im Run-Verzeichnis werden als Checkout-Code abgelehnt (`insideDir(program, dir)` → ClassDefect). Zusätzlich hat npm gar kein `env`-Subkommando (`npm env NPM_CONFIG_CACHE` → „Unknown command“, npm 9.2.0).

## Fix

Zwei Stellen, beide in der Engine (kein Produktcode des geprüften Projekts):

1. **`toolEnv`-Fallback für den npm-Cache** (`internal/verify/engine/sandbox_profile.go`): Wenn das deklarierte Programm im Checkout liegt oder kein `env`-Subkommando kennt, antwortet die Engine den npm-Cache aus dem Operator-Zustand — `NPM_CONFIG_CACHE`/`npm_config_cache` aus der Verifier-Umgebung, sonst das dokumentierte Default `~/.npm` (npm-Config-Doku: Posix-Default `~/.npm`, Env `npm_config_*` hat Vorrang). Es wird **kein Checkout-Code ausgeführt**; die Antwort kommt aus `operatorHome()` und der Prozessumgebung. `refuseUnsafeMount` beurteilt den Mount danach unverändert (toolchainNamed), sensible Home-Verzeichnisse bleiben geschlossen.
2. **Katalog** (`internal/verify/claimtypes/languages.yaml`, `node`): `sandbox_readonly: ['{toolenv:NPM_CONFIG_CACHE}']`, `sandbox_env: NPM_CONFIG_CACHE: '{toolenv:NPM_CONFIG_CACHE}'`, `requires: [node, npm]`. Projektprofile erben das Feld-für-Feld; deskmems typescript-Eintrag kann es übernehmen, setzt es aber nicht voraus.

`--unshare-net` bleibt; der Cache wird read-only gebunden, kein schreibbarer Host-Baum. Die Credentials des Operators (`~/.npmrc`) bleiben unter dem Home-tmpfs unerreichbar; exponiert wird nur der Paket-Cache (`_cacache`/`_npx`), dieselbe Klasse wie der bestehende `{toolenv:GOMODCACHE}`-Mount des Go-Profils.

## GREEN-Beweis

Derselbe Klon, Sandbox + `--ro-bind ~/.npm` + `npm_config_cache=~/.npm`:

```
== GREEN-Kandidat: +ro-bind ~/.npm + npm_config_cache ==
 ✓ test/dom-free.test.ts (2 tests) 13ms
 Test Files  126 passed (126)
      Tests  1544 passed (1544)
```

Unit-Tests (RED → GREEN):

```
go test ./internal/verify/engine/ -run 'TestSandboxExtrasJsScriptMountsNpmCache|TestToolEnvNpmCachePrefersOperatorEnv' -count=1 -v
=== RUN   TestSandboxExtrasJsScriptMountsNpmCache
--- PASS: TestSandboxExtrasJsScriptMountsNpmCache (0.00s)
=== RUN   TestToolEnvNpmCachePrefersOperatorEnv
--- PASS: TestToolEnvNpmCachePrefersOperatorEnv (0.00s)
```

Vor dem Fix: `undefined: jsDefaultToolEnv` (Build rot) bzw. für den Script-Fall ClassDefect „inside the run directory“.

## Grenzen

- Der Cache muss die Pakete des geprüften Projekts enthalten (hier: deskmem-Cache mit typescript/vitest). Fehlt ein Paket, bleibt `npm ci --offline` rot — ehrlich rot, kein 77 mehr.
- `npm ci --offline` schreibt in den Cache (`_cacache/tmp`); der read-only Mount reichte im Beweis, weil deskmems Skript zuerst offline versuchte und der Cache die Pakete bereits enthielt. Projekte, deren `npm ci` in einen leeren Cache schreiben muss, brauchen weiterhin Netz oder einen warmen Cache.
- Kein Merge, kein Deploy (Orchestrator-Sache).
