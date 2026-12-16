package jvmmessaging

// maxChainDepth bounds how many superclasses are followed for one call, so a very deep chain ends as an Unresolved
// use instead of stalling the scan. A cycle is caught earlier, by the visited set.
const maxChainDepth = 64

// declared is a type declared in one parsed file of the Repository.
type declared struct {
	file  File
	class string
}

// chains finds the publisher fields that classes inherit, within the Repository only.
type chains struct {
	byName map[string]declared // qualified type name to its declaration
}

// newChains indexes every type declared by the parsed files.
func newChains(files []parsedFile) chains {
	c := chains{byName: map[string]declared{}}
	for _, rec := range files {
		for _, t := range rec.parsed.Types {
			c.byName[join(rec.parsed.Package, t)] = declared{file: rec.parsed, class: t}
		}
	}
	return c
}

// publisherVerdict is what following a receiver up the superclass chain came to.
type publisherVerdict int

const (
	// foundPublisher: a superclass in the Repository declares a publisher field of that name.
	foundPublisher publisherVerdict = iota
	// notPublisher: the chain ends inside the Repository without such a field, so the call is not a publish.
	notPublisher
	// unknownPublisher: the chain leaves the Repository, cannot be resolved, loops or is too deep.
	unknownPublisher
)

// publisherOf follows the superclasses of the class that makes the call, starting from f, looking for a publisher
// field named after the call's receiver. A superclass that is not declared in the Repository, a name that cannot be
// resolved from its file's imports, a cycle and a chain over maxChainDepth are unknownPublisher.
func (c chains) publisherOf(f File, site PublishSite) publisherVerdict {
	seen := map[string]bool{}
	class := site.Class
	for depth := 0; depth < maxChainDepth; depth++ {
		written, ok := f.Extends[class]
		if !ok {
			return notPublisher
		}
		name, res := resolve(f, class, nil, written)
		if res != resolved {
			return unknownPublisher
		}
		if seen[name] {
			return unknownPublisher
		}
		seen[name] = true
		d, ok := c.byName[name]
		if !ok {
			return unknownPublisher
		}
		for _, pf := range d.file.PublisherFields {
			if pf.Class == d.class && pf.Name == site.Receiver {
				return foundPublisher
			}
		}
		f, class = d.file, d.class
	}
	return unknownPublisher
}
