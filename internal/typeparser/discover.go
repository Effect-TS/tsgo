package typeparser

import "strings"

import "github.com/effect-ts/tsgo/internal/readonly"

import "github.com/microsoft/TypeScript/tsc/shim/ast"

import "github.com/microsoft/TypeScript/tsc/shim/packagejson"

// DiscoveredPackage represents a package found in the program's source files.
type DiscoveredPackage struct {
	name             string
	version          *string
	dependsOnEffect  bool
	referencesReact  bool
	packageDirectory string
}

func (r DiscoveredPackage) Name() string { return r.name }

func (r DiscoveredPackage) Version() (string, bool) {
	if r.version == nil {
		return "", false
	}
	return *r.version, true
}

func (r DiscoveredPackage) DependsOnEffect() bool { return r.dependsOnEffect }

// ReferencesReact reports whether the package is React (`react` or
// `@types/react`) or lists `react` among its dependencies. devDependencies
// only count for packages outside node_modules, since an installed package's
// devDependencies never reach the program.
func (r DiscoveredPackage) ReferencesReact() bool { return r.referencesReact }

func (r DiscoveredPackage) PackageDirectory() string { return r.packageDirectory }

// packageKey is used for deduplication of discovered packages.
type packageKey struct {
	name    string
	version string
	hasVer  bool
}

// EffectMajorVersion represents the detected major version of the Effect library.
type EffectMajorVersion int

const (
	EffectMajorUnknown EffectMajorVersion = 0
	EffectMajorV3      EffectMajorVersion = 3
	EffectMajorV4      EffectMajorVersion = 4
)

// String returns the string representation of the Effect major version.
func (v EffectMajorVersion) String() string {
	switch v {
	case EffectMajorV3:
		return "v3"
	case EffectMajorV4:
		return "v4"
	default:
		return "unknown"
	}
}

// DetectEffectVersion detects the major version of the Effect library from the program's
// source files. Returns EffectMajorUnknown if no Effect dependency is found or if
// conflicting versions are detected. The result is cached per checker lifetime.
func (tp *TypeParser) DetectEffectVersion() EffectMajorVersion {
	if tp == nil || tp.checker == nil {
		return EffectMajorUnknown
	}
	if tp.links.detectEffectVersionComputed {
		return tp.links.detectEffectVersionValue
	}
	result := tp.detectEffectVersionUncached()
	tp.links.detectEffectVersionValue = result
	tp.links.detectEffectVersionComputed = true
	return result
}

// detectEffectVersionUncached performs the actual version detection logic.
func (tp *TypeParser) detectEffectVersionUncached() EffectMajorVersion {
	packages := tp.DiscoverPackages()

	var detected EffectMajorVersion
	found := false

	for _, pkg := range packages.All() {
		if pkg.name != "effect" {
			continue
		}

		var major EffectMajorVersion
		switch {
		case pkg.version == nil:
			major = EffectMajorUnknown
		case len(*pkg.version) > 0:
			switch (*pkg.version)[0] {
			case '3':
				major = EffectMajorV3
			case '4':
				major = EffectMajorV4
			default:
				major = EffectMajorUnknown
			}
		default:
			major = EffectMajorUnknown
		}

		if !found {
			detected = major
			found = true
		} else if detected != major {
			return EffectMajorUnknown
		}
	}

	if !found {
		return EffectMajorUnknown
	}
	return detected
}

// SupportedEffectVersion returns the normalized supported Effect major version.
// It returns EffectMajorV4 when v4 is detected, and EffectMajorV3 for all other
// outcomes (including unknown). This is the central extension point for future
// compiler-option-based version forcing. The result is cached per checker lifetime.
func (tp TypeParser) SupportedEffectVersion() EffectMajorVersion {
	if tp.checker == nil {
		return EffectMajorV3
	}
	if tp.DetectEffectVersion() == EffectMajorV4 {
		return EffectMajorV4
	}
	return EffectMajorV3
}

// DetectEffectVersionString returns the exact version string of the Effect library.
// Returns "unknown" if no Effect dependency is found, if the version is nil, or if
// conflicting versions are detected.
func (tp *TypeParser) DetectEffectVersionString() string {
	if tp == nil || tp.checker == nil {
		return "unknown"
	}
	packages := tp.DiscoverPackages()

	var detected string
	found := false

	for _, pkg := range packages.All() {
		if pkg.name != "effect" || pkg.version == nil {
			continue
		}

		if !found {
			detected = *pkg.version
			found = true
		} else if detected != *pkg.version {
			return "unknown"
		}
	}

	if !found {
		return "unknown"
	}
	return detected
}

// ReferencesReact reports whether any package discovered in the program,
// including the project's own package.json, is React or depends on it.
// The result is cached per checker lifetime.
func (tp *TypeParser) ReferencesReact() bool {
	if tp == nil || tp.checker == nil {
		return false
	}
	if tp.links.referencesReactComputed {
		return tp.links.referencesReactValue
	}
	result := false
	for _, pkg := range tp.DiscoverPackages().All() {
		if pkg.referencesReact {
			result = true
			break
		}
	}
	tp.links.referencesReactValue = result
	tp.links.referencesReactComputed = true
	return result
}

// DiscoverPackages iterates all source files in the program, resolves each one's
// nearest package.json, and returns a deduplicated list of discovered packages.
// Results are cached per checker so repeated calls within the same check cycle
// (from DetectEffectVersion, DetectEffectVersionString, duplicatePackage rule, etc.)
// do not re-scan all source files.
func (tp *TypeParser) DiscoverPackages() readonly.Slice[DiscoveredPackage] {
	if tp == nil || tp.checker == nil {
		return readonly.Slice[DiscoveredPackage]{}
	}

	if tp.links.discoverPackagesComputed {
		return readonly.New(tp.links.discoverPackagesValue)
	}

	result := tp.discoverPackagesUncached()
	tp.links.discoverPackagesValue = result
	tp.links.discoverPackagesComputed = true
	return readonly.New(result)
}

// discoverPackagesUncached performs the actual source file scan.
func (tp *TypeParser) discoverPackagesUncached() []DiscoveredPackage {
	prog, ok := tp.program.(sourceFileProgram)
	if !ok || prog == nil {
		return nil
	}

	pjProg, hasPjProg := tp.program.(packageJsonProgram)

	seen := make(map[packageKey]struct{})
	var result []DiscoveredPackage
	for _, sf := range prog.SourceFiles() {
		if sf == nil {
			continue
		}

		pkg := tp.PackageJsonForSourceFile(sf)
		if pkg == nil {
			continue
		}

		name, ok := pkg.Name.GetValue()
		if !ok {
			continue
		}

		key := packageKey{name: name}
		var verPtr *string

		if ver, ok := pkg.Version.GetValue(); ok {
			key.version = ver
			key.hasVer = true
			verPtr = &ver
		}

		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		dependsOnEffect := false
		if peerDeps, ok := pkg.PeerDependencies.GetValue(); ok {
			_, dependsOnEffect = peerDeps["effect"]
		}

		installed := strings.Contains(string(sf.FileName()), "/node_modules/")
		referencesReact := name == "react" || name == "@types/react" || packageDependsOn(pkg, "react", !installed)

		var pkgDir string
		if hasPjProg {
			meta := pjProg.GetSourceFileMetaData(ast.SourceFilePath(sf))
			pkgDir = string(meta.PackageJsonDirectory)
		}

		result = append(result, DiscoveredPackage{
			name:             name,
			version:          verPtr,
			dependsOnEffect:  dependsOnEffect,
			referencesReact:  referencesReact,
			packageDirectory: pkgDir,
		})
	}

	return result
}

// packageDependsOn reports whether name is listed in the dependencies,
// peerDependencies or optionalDependencies of pkg, or in its devDependencies
// when includeDev is set.
func packageDependsOn(pkg *packagejson.PackageJson, name string, includeDev bool) bool {
	fields := []packagejson.Expected[map[string]string]{
		pkg.Dependencies,
		pkg.PeerDependencies,
		pkg.OptionalDependencies,
	}
	if includeDev {
		fields = append(fields, pkg.DevDependencies)
	}
	for _, field := range fields {
		if deps, ok := field.GetValue(); ok {
			if _, ok := deps[name]; ok {
				return true
			}
		}
	}
	return false
}
