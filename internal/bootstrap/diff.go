package bootstrap

import (
	"fmt"
	"strings"
)

type diffOp struct {
	kind byte
	line string
}

// UnifiedDiff renders a compact unified diff. It intentionally puts the whole file in one hunk:
// workspace.yaml files are small, and a simple complete diff is easier to review than a clever one.
func UnifiedDiff(oldText, newText, oldName, newName string) string {
	oldLines := splitDiffLines(oldText)
	newLines := splitDiffLines(newText)
	ops := lineOperations(oldLines, newLines)
	changed := false
	for _, op := range ops {
		if op.kind != ' ' {
			changed = true
			break
		}
	}
	if !changed {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s\n@@ -1,%d +1,%d @@\n", oldName, newName, len(oldLines), len(newLines))
	for _, op := range ops {
		b.WriteByte(op.kind)
		b.WriteString(op.line)
		b.WriteByte('\n')
	}
	return b.String()
}

func splitDiffLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func lineOperations(a, b []string) []diffOp {
	// Dynamic-programming longest common subsequence. workspace.yaml is small, so the
	// quadratic table is preferable to pulling in a diff dependency.
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var ops []diffOp
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case j < len(b) && (i == len(a) || dp[i][j+1] > dp[i+1][j]):
			ops = append(ops, diffOp{'+', b[j]})
			j++
		case i < len(a):
			ops = append(ops, diffOp{'-', a[i]})
			i++
		}
	}
	return ops
}
