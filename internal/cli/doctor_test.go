package cli

import (
	"strings"
	"testing"
)

func TestPathCheckPassesWhenExeDirOnLoginPATH(t *testing.T) {
	res := pathCheck(pathEnv{
		exeDir:    "/usr/local/bin",
		loginPATH: "/usr/local/bin:/usr/bin:/bin",
		shell:     "/bin/zsh",
	})
	if !res.ok {
		t.Fatalf("want pass, got fail: %s", res.fix)
	}
}

func TestPathCheckNormalizesTrailingSlashes(t *testing.T) {
	res := pathCheck(pathEnv{
		exeDir:    "/usr/local/bin/",
		loginPATH: "/usr/local/bin:/usr/bin",
		shell:     "/bin/bash",
	})
	if !res.ok {
		t.Fatalf("want pass after slash normalization, got fail: %s", res.fix)
	}
}

func TestPathCheckFailsWithFixForZsh(t *testing.T) {
	res := pathCheck(pathEnv{
		exeDir:    "/home/user/.local/bin",
		loginPATH: "/usr/local/bin:/usr/bin:/bin",
		shell:     "/bin/zsh",
		home:      "/home/user",
	})
	if res.ok {
		t.Fatal("want fail when exe dir missing from login PATH")
	}
	if !strings.Contains(res.fix, "/home/user/.local/bin") {
		t.Fatalf("fix must name the missing directory, got %q", res.fix)
	}
	if !strings.Contains(res.fix, ".zshrc") && !strings.Contains(res.fix, ".zprofile") {
		t.Fatalf("fix must name a zsh profile file, got %q", res.fix)
	}
	if !strings.Contains(res.fix, "PATH") {
		t.Fatalf("fix must mention PATH, got %q", res.fix)
	}
}

func TestPathCheckFailsWithFixForBash(t *testing.T) {
	res := pathCheck(pathEnv{
		exeDir:    "/home/user/go/bin",
		loginPATH: "/usr/bin:/bin",
		shell:     "/bin/bash",
		home:      "/home/user",
	})
	if res.ok {
		t.Fatal("want fail")
	}
	if !strings.Contains(res.fix, ".bashrc") && !strings.Contains(res.fix, ".bash_profile") {
		t.Fatalf("fix must name a bash profile file, got %q", res.fix)
	}
}

func TestPathCheckUnknownShellFallsBackToGenericProfileHint(t *testing.T) {
	res := pathCheck(pathEnv{
		exeDir:    "/opt/bin",
		loginPATH: "/usr/bin:/bin",
		shell:     "",
		home:      "/home/user",
	})
	if res.ok {
		t.Fatal("want fail")
	}
	if !strings.Contains(res.fix, "PATH") || !strings.Contains(res.fix, "/opt/bin") {
		t.Fatalf("fix must mention PATH and the directory, got %q", res.fix)
	}
}

func TestDoctorReportsPathCheckAndExitsNonZeroOnFailure(t *testing.T) {
	old := doctorEnv
	defer func() { doctorEnv = old }()
	doctorEnv = func() pathEnv {
		return pathEnv{
			exeDir:    "/home/user/.local/bin",
			loginPATH: "/usr/bin:/bin",
			shell:     "/bin/zsh",
			home:      "/home/user",
		}
	}
	var out strings.Builder
	err := doctor(nil, &out)
	if err == nil {
		t.Fatal("want non-zero exit when a check fails")
	}
	line := out.String()
	if !strings.Contains(line, "FAIL") || !strings.Contains(line, "/home/user/.local/bin") {
		t.Fatalf("want FAIL line naming the directory, got %q", line)
	}
	if !strings.Contains(line, "fix") {
		t.Fatalf("want a fix per line, got %q", line)
	}
}

func TestDoctorPassesWhenPathIsFine(t *testing.T) {
	old := doctorEnv
	defer func() { doctorEnv = old }()
	doctorEnv = func() pathEnv {
		return pathEnv{
			exeDir:    "/usr/local/bin",
			loginPATH: "/usr/local/bin:/usr/bin:/bin",
			shell:     "/bin/zsh",
			home:      "/home/user",
		}
	}
	var out strings.Builder
	if err := doctor(nil, &out); err != nil {
		t.Fatalf("want nil error, got %v", err)
	}
	if !strings.Contains(out.String(), "pass") {
		t.Fatalf("want pass line, got %q", out.String())
	}
}
