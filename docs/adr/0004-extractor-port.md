# Ecosystems plug in as Extractors behind one port; deployment config is read shallowly

Atlas must grow from its first stack (Cargo, Go modules, npm, Flutter/pub, Tauri, Docker, OpenAPI) to JVM, Python, C++, Kubernetes, Terraform and more without changing its core. So the core never parses anything itself. Each build system, framework or deployment tool is an Extractor: an adapter behind one port that reads a Repository and reports facts (Units, Components, Interfaces provided or used, Pins, Entry points, Deployments, External libraries and systems), each tagged Extracted or Inferred. The core merges those facts by Unit key and links them. House conventions that don't deserve code (a pinned-contract file, say) are declared as Convention rules in the Workspace configuration instead.

## Decisions

- **Three stages.** Structure (build systems: Units, Components, dependencies, Pins), then Surface (frameworks: Entry points, Interfaces), then Deployment (tools). Each stage reads the facts of the earlier ones, so framework support is written once, not per build system. Several Extractors may report on the same Unit, and one Extractor may report Units in several languages.
- **One merge.** Precedence is Descriptor, then Extracted, then Inferred. When two Extractors disagree, the conflict is flagged in the Map, not silently resolved.
- **Read files, never run builds.** By default Extractors read manifests, lockfiles, source (via tree-sitter) and config only. Running an ecosystem's own tool (`gradle`, `bazel query`, `cmake`) is opt-in per ecosystem, and the facts it yields are marked as coming from a tool run. Scans stay fast and safe, and CI needs no language toolchains.
- **Deployment is shallow by design.** A Deployment Extractor reports only: which tool it is, which Units it deploys (by image name), the names that link Units (service hostnames, env var names), and the names of shared Topics and data stores. Replicas, resources, IAM, networking, module internals, templating logic and per-environment differences are never read. These details don't help agents find which Units a change touches, and resolving them (Helm templates, Kustomize overlays, Terraform variables) is a deep and costly hole. Do not "improve" this into a full infrastructure model.

## Considered Options

- **Runtime plugins** (npm packages or scripts loaded during a scan): the most open option, but awkward with a single compiled binary and it runs third-party code during scans. Deferred until someone needs an Extractor they cannot contribute upstream.
- **One Extractor per language**: breaks on polyglot build systems (Bazel) and on frameworks shared across build tools (Spring on Maven or Gradle).
