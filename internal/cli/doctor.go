package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// errDoctorFailed is returned when any doctor check fails; it carries no
// message of its own because the failures are printed per line.
var errDoctorFailed = errors.New("doctor: checks failed")

// pathEnv is everything the PATH check needs to know about the machine,
// injected so the check logic stays pure and testable.
type pathEnv struct {
	exeDir    string // directory holding the running atlas binary
	loginPATH string // PATH as a login shell would compute it
	shell     string // the user's login shell (empty when unknown)
	home      string // the user's home directory
}

// checkResult is one doctor line: pass with detail, or fail with a fix.
type checkResult struct {
	name   string
	ok     bool
	warn   bool // a failed check that does not block any Job: reported, exit code unchanged
	detail string
	fix    string
}

// doctorEnv collects the machine state the checks read; replaced in tests.
var doctorEnv = realPathEnv

// realPathEnv resolves the running executable's directory, the login shell's
// PATH and the user's shell and home.
func realPathEnv() pathEnv {
	env := pathEnv{shell: os.Getenv("SHELL")}
	if home, err := os.UserHomeDir(); err == nil {
		env.home = home
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		env.exeDir = filepath.Dir(exe)
	}
	env.loginPATH = loginShellPATH(env.shell)
	return env
}

// loginShellPATH asks the user's login shell for the PATH it would compute;
// when that is impossible it falls back to the current process's PATH.
func loginShellPATH(shell string) string {
	if shell != "" {
		if out, err := exec.Command(shell, "-l", "-c", `printf %s "$PATH"`).Output(); err == nil && len(out) > 0 {
			return string(out)
		}
	}
	return os.Getenv("PATH")
}

// pathCheck reports whether the directory holding the running binary is on
// the PATH a login shell would use, and how to fix it when it is not.
func pathCheck(env pathEnv) checkResult {
	res := checkResult{name: "binary on PATH in a login shell"}
	if env.exeDir == "" {
		res.detail = "could not resolve the running executable"
		res.ok = true // nothing actionable to check against
		return res
	}
	for _, dir := range strings.Split(env.loginPATH, ":") {
		if strings.TrimSuffix(dir, "/") == strings.TrimSuffix(env.exeDir, "/") {
			res.ok = true
			res.detail = env.exeDir + " is on PATH"
			return res
		}
	}
	res.fix = pathFix(env)
	return res
}

// pathFix writes the shell-specific instruction that puts the binary's
// directory on PATH permanently.
func pathFix(env pathEnv) string {
	export := fmt.Sprintf(`export PATH="%s:$PATH"`, env.exeDir)
	profile := "your shell profile"
	switch filepath.Base(env.shell) {
	case "zsh":
		profile = filepath.Join(env.home, ".zshrc")
	case "bash":
		profile = filepath.Join(env.home, ".bashrc")
	}
	return fmt.Sprintf("%s is not on PATH in a login shell; run `echo '%s' >> %s` and open a new shell", env.exeDir, export, profile)
}

// runCmd runs an external command and reports whether it succeeded; replaced in tests.
// A command that hangs on a network or credential prompt is cut off after 20 seconds.
var runCmd = func(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

// doctor prints one line per check, pass, warn or FAIL with a fix, and returns a non-nil
// error when any blocking check fails. A Workspace name limits the Workspace checks to that
// one; otherwise every Workspace in the Workspace list whose Map folder is on this machine is
// checked. The current folder never narrows them.
func doctor(args []string, stdout io.Writer) error {
	name, err := parseNamed(newFlagSet("doctor"), args)
	if err != nil {
		return err
	}
	env := doctorEnv()
	var wsDirs []string
	if name != "" {
		dir, err := resolveWorkspace(name)
		if err != nil {
			return err
		}
		wsDirs = []string{dir}
	} else {
		reg, _ := readRegistry(env.home) // registryChecks reports an unreadable list
		for _, e := range reg.Workspaces {
			dir := e.mapFolder(env.home)
			if _, err := os.Stat(filepath.Join(dir, "workspace.yaml")); err == nil {
				wsDirs = append(wsDirs, dir)
			}
		}
	}
	failed := false
	for _, res := range installChecks(env, wsDirs) {
		switch {
		case res.ok:
			fmt.Fprintf(stdout, "pass  %s: %s\n", res.name, res.detail)
		case res.warn:
			fmt.Fprintf(stdout, "warn  %s — fix: %s\n", res.name, res.fix)
		default:
			failed = true
			fmt.Fprintf(stdout, "FAIL  %s — fix: %s\n", res.name, res.fix)
		}
	}
	if failed {
		return errDoctorFailed
	}
	return nil
}

func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
