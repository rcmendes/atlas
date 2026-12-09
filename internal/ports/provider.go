package ports

import "context"

// ProfileProvider writes a Unit profile for one Unit. unitContext is the Unit's context as JSON (the same shape
// `atlas enrich pending` lists); the result is a Unit profile as JSON, still to be validated by the caller.
type ProfileProvider interface {
	Profile(ctx context.Context, unitContext []byte) ([]byte, error)
}
