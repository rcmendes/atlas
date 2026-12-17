package ports_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/ports"
)

func TestSchemaName(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"src/schema.graphqls", "src/schema.graphqls", true},
		{"${project.basedir}/src/main/resources/schema.graphqls", "src/main/resources/schema.graphqls", true},
		{"${schema.dir}/schema.graphqls", "schema.graphqls", true},
		{"${project.basedir}/../../orders/schema.graphqls", "orders/schema.graphqls", true},
		{"./../api\\schema.graphqls", "api/schema.graphqls", true},
		{"${schema.path}", "${schema.path}", true},
		{"${project.basedir}", "${project.basedir}", true},
		{"https://user:token@host/graphql", "", false},
		{"  ", "", false},
	} {
		got, ok := ports.SchemaName(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("SchemaName(%q) = %q, %v, want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
