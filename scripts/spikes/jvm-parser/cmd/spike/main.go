// Command spike parses the Java files under a directory and prints the fact count.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	jvmparser "spike/jvmparser"
)

func main() {
	root, build := os.Args[1], os.Args[2]
	parser, ok := jvmparser.Parsers()[build]
	if !ok {
		fmt.Fprintln(os.Stderr, "unknown parser build", build)
		os.Exit(2)
	}
	n, files := 0, 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".java") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, _, err := parser.Parse(b, jvmparser.DefaultSettings)
		n += len(f)
		files++
		return err
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(files, "files", n, "facts")
}
