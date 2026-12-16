// Package maven reads Maven pom files into Units and Components. It never runs Maven, never resolves
// external entities and makes no network calls.
package maven

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Caps on what the pom reader accepts; a pom over either is skipped with a warning.
const (
	maxPomBytes = 1 << 20
	maxPomDepth = 64
)

// Extractor reads pom.xml files. A module that runs as a long-lived process (an executable packaging or plugin,
// or a Dockerfile entry point) is a Service unit; every other module is a Component of the Unit whose build it serves.
// A module tree with no running module is one Library unit at its root, holding the other modules as Components.
// Every module that is not a pom aggregator is reported as a published package Interface (its group:artifact), and
// the dependencies on artifacts outside the Repository are reported as registry Dependencies. Whether another
// Repository consumes a module is decided in the core merge, which promotes such a Component to a Library unit.
// shortcut: a module served by several running modules attaches to the first of them by path, and a module no
// running module depends on attaches to the first running module of its tree. A dependency's Pin is the version its own
// pom states, directly or through a property of that pom; one it cannot read stays empty.
type Extractor struct{}

// Name returns the Extractor's name.
func (Extractor) Name() string { return "maven" }

// Stage returns the Structure stage.
func (Extractor) Stage() ports.Stage { return ports.Structure }

type plugin struct {
	artifactID string
	mainClass  bool
}

// managedDep is one entry of a dependencyManagement section as the pom states it.
type managedDep struct{ group, artifact, version, scope, typ string }

type module struct {
	file, dir           string
	groupID, artifactID string
	packaging           string
	modules             []string
	deps                []string // group:artifact
	depVersions         []string // the version of deps[i] as the pom states it, possibly a ${property}
	props               map[string]string
	parentGA            string // group:artifact of the pom this one inherits from, empty when none
	managed             []managedDep
	plugins             []plugin
	running             bool
	parent              *module
	children            []*module
}

// pin resolves a dependency version against the module's own properties; a placeholder it cannot resolve is no Pin.
func (m *module) pin(version string) string {
	if name, ok := strings.CutPrefix(version, "${"); ok && strings.HasSuffix(name, "}") {
		version = m.props[strings.TrimSuffix(name, "}")]
	}
	if strings.Contains(version, "${") {
		return ""
	}
	return version
}

// pinScope is what this pom offers to the poms that inherit from it, resolved against its own group.
func (m *module) pinScope() domain.PinScope {
	s := domain.PinScope{ID: m.gav(), Parent: m.parentGA, Props: m.props}
	for _, d := range m.managed {
		group := d.group
		if group == "" || group == "${project.groupId}" || group == "${pom.groupId}" {
			group = m.groupID
		}
		name := group + ":" + d.artifact
		if d.scope == "import" && d.typ == "pom" {
			s.Imports = append(s.Imports, name)
		} else if d.version != "" {
			if s.Managed == nil {
				s.Managed = map[string]string{}
			}
			s.Managed[name] = d.version
		}
	}
	return s
}

func (m *module) gav() string { return m.groupID + ":" + m.artifactID }

// executablePlugins make a module run no matter how its jar is configured.
var executablePlugins = map[string]bool{"spring-boot-maven-plugin": true, "quarkus-maven-plugin": true, "appassembler-maven-plugin": true}

// mainClassPlugins make a module run when they configure a mainClass.
var mainClassPlugins = map[string]bool{"maven-jar-plugin": true, "maven-shade-plugin": true, "maven-assembly-plugin": true}

func (m *module) runsByBuild() bool {
	if m.packaging == "war" {
		return true
	}
	for _, p := range m.plugins {
		if executablePlugins[p.artifactID] || (mainClassPlugins[p.artifactID] && p.mainClass) {
			return true
		}
	}
	return false
}

// customEntity matches a reference to a declared entity such as &xxe;, but not the five predefined ones.
// readPom drops them before parsing: nothing ever expands them, and an undefined reference would fail the file.
var customEntity = regexp.MustCompile(`&[A-Za-z_][A-Za-z0-9_.-]*;`)

func dropEntityRefs(raw []byte) []byte {
	return customEntity.ReplaceAllFunc(raw, func(ref []byte) []byte {
		switch string(ref) {
		case "&amp;", "&lt;", "&gt;", "&quot;", "&apos;":
			return ref
		}
		return nil
	})
}

// readPom parses one pom without resolving entities: encoding/xml never reads external entities, and the
// references to declared ones are removed first. A DOCTYPE with entity declarations is read as an ignored directive.
func readPom(file string, raw []byte) (*module, error) {
	if len(raw) > maxPomBytes {
		return nil, fmt.Errorf("larger than the %d byte cap", maxPomBytes)
	}
	dec := xml.NewDecoder(bytes.NewReader(dropEntityRefs(raw)))
	m := &module{file: file, dir: strings.TrimSuffix(path.Dir(file), ".")}
	var stack []string
	var text []*strings.Builder
	var dGroup, dArtifact, dVersion string
	var pGroup, pArtifact string
	var md managedDep
	var cur plugin
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			text = append(text, &strings.Builder{})
			if len(stack) > maxPomDepth {
				return nil, fmt.Errorf("nested deeper than the %d level cap", maxPomDepth)
			}
			switch strings.Join(stack, "/") {
			case "project/dependencies/dependency":
				dGroup, dArtifact, dVersion = "", "", ""
			case "project/build/plugins/plugin":
				cur = plugin{}
			case "project/dependencyManagement/dependencies/dependency":
				md = managedDep{}
			}
		case xml.CharData:
			if len(text) > 0 {
				text[len(text)-1].Write(t)
			}
		case xml.EndElement:
			p := strings.Join(stack, "/")
			v := strings.TrimSpace(text[len(text)-1].String())
			stack, text = stack[:len(stack)-1], text[:len(text)-1]
			switch p {
			case "project/groupId":
				m.groupID = v
			case "project/parent/groupId":
				pGroup = v
				if m.groupID == "" {
					m.groupID = v
				}
			case "project/parent/artifactId":
				pArtifact = v
			case "project/dependencyManagement/dependencies/dependency/groupId":
				md.group = v
			case "project/dependencyManagement/dependencies/dependency/artifactId":
				md.artifact = v
			case "project/dependencyManagement/dependencies/dependency/version":
				md.version = v
			case "project/dependencyManagement/dependencies/dependency/scope":
				md.scope = v
			case "project/dependencyManagement/dependencies/dependency/type":
				md.typ = v
			case "project/dependencyManagement/dependencies/dependency":
				m.managed = append(m.managed, md)
			case "project/artifactId":
				m.artifactID = v
			case "project/packaging":
				m.packaging = v
			case "project/modules/module":
				if v != "" {
					m.modules = append(m.modules, v)
				}
			case "project/dependencies/dependency/groupId":
				dGroup = v
			case "project/dependencies/dependency/artifactId":
				dArtifact = v
			case "project/dependencies/dependency/version":
				dVersion = v
			case "project/dependencies/dependency":
				switch dGroup {
				case "", "${project.groupId}", "${pom.groupId}":
					dGroup = "\x00own"
				}
				m.deps = append(m.deps, dGroup+":"+dArtifact)
				m.depVersions = append(m.depVersions, dVersion)
			case "project/build/plugins/plugin/artifactId":
				cur.artifactID = v
			case "project/build/plugins/plugin":
				m.plugins = append(m.plugins, cur)
			default:
				if name, ok := strings.CutPrefix(p, "project/properties/"); ok && !strings.Contains(name, "/") {
					if m.props == nil {
						m.props = map[string]string{}
					}
					m.props[name] = v
				}
				if strings.HasPrefix(p, "project/build/plugins/plugin/configuration/") && strings.HasSuffix(p, "/mainClass") {
					cur.mainClass = true
				}
			}
		}
	}
	if m.packaging == "" {
		m.packaging = "jar"
	}
	if pGroup != "" && pArtifact != "" {
		m.parentGA = pGroup + ":" + pArtifact
	}
	return m, nil
}

func isPomFile(file string) bool {
	if path.Base(file) != "pom.xml" {
		return false
	}
	for _, seg := range strings.Split(path.Dir(file), "/") {
		if seg == "src" || seg == "target" {
			return false // test data and build output, not a module
		}
	}
	return true
}

// Extract builds the Units. It returns ports.Warnings next to the facts when it skipped a pom.
func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var mods []*module
	var warns ports.Warnings
	byDir := map[string]*module{}
	for _, file := range v.Files() {
		if !isPomFile(file) {
			continue
		}
		raw, _ := v.Read(file)
		m, err := readPom(file, raw)
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: pom skipped: %v", file, err))
			continue
		}
		mods = append(mods, m)
		byDir[m.dir] = m
	}
	sort.SliceStable(mods, func(i, j int) bool { return mods[i].dir < mods[j].dir })
	for _, m := range mods {
		if m.groupID == "" {
			m.groupID = "\x00own"
		}
		for i, d := range m.deps {
			m.deps[i] = strings.Replace(d, "\x00own", m.groupID, 1)
		}
		for _, name := range m.modules {
			dir := path.Clean(path.Join(m.dir, name))
			if strings.HasSuffix(dir, ".xml") {
				dir = path.Dir(dir)
			}
			if dir == "." {
				dir = ""
			}
			if c := byDir[dir]; c != nil && c != m && c.parent == nil {
				c.parent = m
				m.children = append(m.children, c)
			}
		}
	}
	markRunning(v, mods)
	byGAV := map[string]*module{}
	for _, m := range mods {
		if _, dup := byGAV[m.gav()]; !dup {
			byGAV[m.gav()] = m
		}
	}
	var out []domain.UnitFact
	for _, root := range mods {
		if root.parent != nil {
			continue
		}
		facts, err := treeUnits(v, root, byGAV)
		if err != nil {
			return nil, err
		}
		out = append(out, facts...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if len(warns) > 0 {
		return out, warns
	}
	return out, nil
}

// markRunning sets running on modules that run by build config or by a Dockerfile entry point in their folder.
func markRunning(v ports.RepositoryView, mods []*module) {
	for _, m := range mods {
		m.running = m.runsByBuild()
	}
	for _, file := range v.Files() {
		if !ports.IsDockerfile(file) {
			continue
		}
		// only a module whose own folder holds the Dockerfile owns it, and a packaging=pom aggregator never runs
		var owner *module
		for _, m := range mods {
			if m.dir == path.Dir(file) || (m.dir == "" && path.Dir(file) == ".") {
				owner = m
			}
		}
		if owner != nil && owner.packaging == "pom" {
			continue
		}
		if raw, _ := v.Read(file); owner != nil && hasEntryPoint(raw) {
			owner.running = true
		}
	}
}

func hasEntryPoint(dockerfile []byte) bool {
	for _, line := range strings.Split(string(dockerfile), "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && (strings.EqualFold(f[0], "ENTRYPOINT") || strings.EqualFold(f[0], "CMD")) {
			return true
		}
	}
	return false
}

func walk(m *module, visit func(*module)) {
	visit(m)
	for _, c := range m.children {
		walk(c, visit)
	}
}

// treeUnits turns one module tree into Units.
func treeUnits(v ports.RepositoryView, root *module, byGAV map[string]*module) ([]domain.UnitFact, error) {
	var all, running []*module
	inTree := map[*module]bool{}
	walk(root, func(m *module) { all = append(all, m); inTree[m] = true })
	sort.SliceStable(all, func(i, j int) bool { return all[i].dir < all[j].dir })
	for _, m := range all {
		if m.running {
			running = append(running, m)
		}
	}
	if len(running) == 0 {
		running = []*module{root}
	}
	isUnit := map[*module]bool{}
	for _, m := range running {
		isUnit[m] = true
	}
	owner := map[*module]*module{}
	for _, u := range running {
		seen := map[*module]bool{u: true}
		queue := []*module{u}
		for len(queue) > 0 {
			m := queue[0]
			queue = queue[1:]
			for _, d := range m.deps {
				c := byGAV[d]
				if c == nil || seen[c] || !inTree[c] || isUnit[c] {
					continue
				}
				seen[c] = true
				if owner[c] == nil {
					owner[c] = u
				}
				queue = append(queue, c)
			}
		}
	}
	units := map[*module]*domain.UnitFact{}
	var out []domain.UnitFact
	for _, u := range running {
		key, err := domain.UnitKeyOf(v.Name(), u.dir)
		if err != nil {
			return nil, err
		}
		kind := domain.Service
		if !u.running {
			kind = domain.Library
		}
		units[u] = &domain.UnitFact{
			UnitKey: key, Path: u.dir, DisplayName: u.name(v), Kind: kind, Provenance: domain.Extracted,
			Source: ports.Source(v, "maven", u.file),
		}
	}
	for _, m := range all {
		if isUnit[m] || m.packaging == "pom" {
			continue // aggregators and parents only organise the build
		}
		u := owner[m]
		if u == nil {
			u = running[0]
		}
		rel, up := relPath(u.dir, m.dir)
		key, err := domain.ComponentKeyOf(units[u].UnitKey, rel)
		if err != nil {
			return nil, err
		}
		if up {
			// a module outside the Unit's folder is keyed by its own Repository path, so the key stays clean
			uk, err := domain.UnitKeyOf(v.Name(), m.dir)
			if err != nil {
				return nil, err
			}
			key = domain.ComponentKey(uk)
		}
		units[u].Components = append(units[u].Components, domain.Component{
			Key: key, Path: rel, DisplayName: m.name(v), Provenance: domain.Extracted, Source: ports.Source(v, "maven", m.file),
		})
		reportModule(v, units[u], m, key, byGAV)
	}
	// every pom of the tree offers its Pin scope; one Unit carries them all, and the core finds them by ID
	for _, m := range all {
		if !strings.Contains(m.gav(), "\x00") && m.artifactID != "" {
			units[running[0]].PinScopes = append(units[running[0]].PinScopes, m.pinScope())
		}
	}
	sort.SliceStable(units[running[0]].PinScopes, func(i, j int) bool {
		return units[running[0]].PinScopes[i].ID < units[running[0]].PinScopes[j].ID
	})
	for _, u := range running {
		reportModule(v, units[u], u, "", byGAV)
		sort.SliceStable(units[u].Provides, func(i, j int) bool { return units[u].Provides[i].Name < units[u].Provides[j].Name })
		out = append(out, *units[u])
	}
	return out, nil
}

// reportModule adds the package Interface m publishes and the Dependencies it declares on artifacts that no module of
// the Repository builds. comp is m's Component key, empty when m is the Unit itself.
func reportModule(v ports.RepositoryView, u *domain.UnitFact, m *module, comp domain.ComponentKey, byGAV map[string]*module) {
	src := ports.Source(v, "maven", m.file)
	if m.packaging != "pom" && m.artifactID != "" && !strings.Contains(m.gav(), "\x00") {
		u.Provides = append(u.Provides, domain.Interface{Kind: domain.Package, Name: m.gav(), Provenance: domain.Extracted, Source: src, Component: comp})
	}
	seen := map[string]bool{}
	for i, d := range m.deps {
		if seen[d] || byGAV[d] != nil || strings.Contains(d, "\x00") || strings.Contains(d, "${") || strings.HasSuffix(d, ":") {
			continue
		}
		seen[d] = true
		dep := domain.Dependency{Component: comp, Name: d, Kind: domain.RegistryDependency, Pin: m.pin(m.depVersions[i]), Source: src}
		if dep.Pin == "" && !strings.Contains(m.gav(), "\x00") {
			// the pom states no usable version: the core looks for it in the poms this one inherits from
			dep.PinScope, dep.PinExpr = m.gav(), m.depVersions[i]
		}
		u.Dependencies = append(u.Dependencies, dep)
	}
}

func (m *module) name(v ports.RepositoryView) string {
	switch {
	case m.artifactID != "":
		return m.artifactID
	case m.dir == "":
		return v.Name().Folder()
	}
	return path.Base(m.dir)
}

// relPath is dir relative to unitDir, and whether it climbs out of it ("../x").
func relPath(unitDir, dir string) (string, bool) {
	if unitDir == "" {
		return dir, false
	}
	if strings.HasPrefix(dir, unitDir+"/") {
		return strings.TrimPrefix(dir, unitDir+"/"), false
	}
	// strip the common leading folders
	a, b := strings.Split(unitDir, "/"), strings.Split(dir, "/")
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return strings.Repeat("../", len(a)-i) + strings.Join(b[i:], "/"), true
}
