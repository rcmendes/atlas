package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// largeRepository builds a clone of acme/big with about 3000 files of mixed kinds in one commit, with fixed
// dates so its SHA, and so the Map, is the same on every run.
func largeRepository(tb testing.TB) (root, ws string) {
	tb.Helper()
	root, ws = tb.TempDir(), tb.TempDir()
	repo := filepath.Join(root, "big")
	put := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, p)), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	put("go.mod", "module github.com/acme/big\n\ngo 1.22\n\nrequire github.com/acme/lib v1.2.0\n")
	put("main.go", "package main\n\nfunc main() {}\n")
	put("cmd/tool/main.go", "package main\n\nfunc main() {}\n")
	put("README.md", "# big\n")
	put("AGENTS.md", "agents\n")
	put("Dockerfile", "FROM scratch\nENTRYPOINT [\"/app\", \"--flag\"]\n")
	put("java/pom.xml", "<project><groupId>com.acme</groupId><artifactId>big-java</artifactId><version>1.0</version></project>\n")
	put("rust/Cargo.toml", "[package]\nname = \"big-rs\"\nversion = \"0.1.0\"\n")
	put("rust/src/main.rs", "fn main() {}\n")
	put("web/package.json", `{"name":"big-web","main":"index.js","bin":"cli.js","scripts":{"start":"node ."}}`+"\n")
	put("app/pubspec.yaml", "name: big_app\n")
	put("app/lib/main.dart", "void main() {}\n")
	put("empty.txt", "")
	put("web/node_modules/dep/package.json", `{"name":"dep","bin":"x.js"}`+"\n")
	put("fixtures/go.mod", "module github.com/acme/fixture\n")
	for i := range 1000 {
		put(fmt.Sprintf("internal/p%d/f%d.go", i/50, i), fmt.Sprintf("package p%d\n\nimport \"fmt\"\n\nfunc F%d() { fmt.Println(%d) }\n", i/50, i, i))
		put(fmt.Sprintf("java/src/main/java/com/acme/C%d.java", i), fmt.Sprintf("package com.acme;\n\npublic class C%d {}\n", i))
		if i%2 == 0 {
			put(fmt.Sprintf("config/c%d.yaml", i), fmt.Sprintf("name: c%d\nvalue: %d\n", i, i))
		} else {
			put(fmt.Sprintf("data/d%d.json", i), fmt.Sprintf("{\"id\": %d}\n", i))
		}
	}
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			tb.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("remote", "add", "origin", "git@github.com:acme/big.git")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/big.git")), 0o644); err != nil {
		tb.Fatal(err)
	}
	return root, ws
}

// BenchmarkScanLargeRepository times a full scan of one large Repository. With ATLAS_BENCH_MAP set, the
// first scan's map.json is copied there, so the Map of two builds can be compared byte for byte.
func BenchmarkScanLargeRepository(b *testing.B) {
	root, ws := largeRepository(b)
	b.ResetTimer()
	for i := range b.N {
		if err := os.Remove(filepath.Join(ws, "map.json")); err != nil && !os.IsNotExist(err) {
			b.Fatal(err)
		}
		if code, errOut := atlas(root, ws); code != 0 {
			b.Fatalf("scan exit %d:\n%s", code, errOut)
		}
		if out := os.Getenv("ATLAS_BENCH_MAP"); out != "" && i == 0 {
			raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
			if err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(out, raw, 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkScanLargeRepositoryUnchanged times a rescan of the same large Repository by a release build, which
// reuses the first scan's result. Before the timer it checks the reused Map is byte for byte a --fresh scan's.
func BenchmarkScanLargeRepositoryUnchanged(b *testing.B) {
	releaseBuild(b)
	root, ws := largeRepository(b)
	scanMap(b, root, ws)
	got, log := scanMap(b, root, ws)
	if !strings.Contains(log, "reused=1 scanned=0") {
		b.Fatalf("rescan did not reuse the Repository:\n%s", log)
	}
	sameAsFresh(b, root, ws, got)
	b.ResetTimer()
	for range b.N {
		if code, errOut := atlas(root, ws); code != 0 {
			b.Fatalf("scan exit %d:\n%s", code, errOut)
		}
	}
}
