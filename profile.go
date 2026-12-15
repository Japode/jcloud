// jcloud.yml: the platform's own statement of where things are (JCT2).
//
// Every path jcloud opened used to be a literal in its code, spelled the way the
// Japode platform spells it: services/*/japode.yml, caddy/sites/<name>.caddy,
// container_name: japode-<name>, .deploy-state/images.env, the scripts/deploy.sh
// argv, addons/<type>/addon.yml. A second platform keeps the same facts under other
// names, and against those literals every check refused it before asking one real
// question.
//
// So the platform root may carry one file that names them. Absent, every value is
// the one Japode uses, which is why the Japode platform changes no byte. It is data
// the platform repository carries, for addon.yml's reason: what a check holds a tree
// to sits in the same git log as the tree. jcloud reads it and never fetches one.
//
// It names a layout and nothing more. It does not render: JC34 refused generating
// compose files or routes from a manifest, and a second platform does not reopen
// that.
//
// The templates use three words. {name} is the manifest's short name, {NAME} is
// that name as SCREAM spells it (the variable prefix), and {type} is a need's type.
// {image} is the resolved image, and only the deploy command takes it. volume_name
// alone takes {name_}, the short name with `-` as `_` in lower case, and {volume},
// the manifest volume's own name (JCT53), or {volume_}, that name with `-` as `_`
// (JCT57). env_key alone takes {prefix}, the
// manifest's env_prefix, and {var}, the variable's own name (JCT54).
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProfileFile is what a platform root carries to describe itself.
const ProfileFile = "jcloud.yml"

// Profile is the layout every command reads a platform through. The fields are
// resolved: a key jcloud.yml left out holds the Japode value, so nothing
// downstream asks whether one was given.
type Profile struct {
	Manifest        string // where a manifest sits, with {name}; or one literal path (JCT44)
	ServiceDirTmpl  string // service_dir: where the compose file sits, with {name}; "" for beside the manifest
	RoutePath       string // the route source, with {name}
	RouteKind       string // the grammar that source is written in
	ContainerPrefix string // what container_name puts in front of the short name
	ImageVar        string // the variable the deploy pins an image in, with {NAME}
	PinFile         string // where the deploy writes those variables
	Deploy          string // the command `up` prints, with {name} and {image}
	Addon           string // where a need's provider sits, with {type}

	// The compose key a manifest volume is mounted from (JCT53), with {name} or
	// {name_} and {volume} or {volume_} (JCT57). Japode's is {name}-{volume}; a platform whose live
	// volumes are spelled otherwise says so here, since renaming a volume that holds
	// data is a migration and not a configuration change.
	VolumeName string

	// How a variable's configuration key is spelled (JCT54), with {prefix} and
	// {var}. Japode's is {prefix}{var}. It is apart from env_prefix, which says
	// which keys a service owns: a platform that reads TURING_URL from
	// VIGLET_TURING_URL spells VIGLET_{var} and keeps env_prefix VIGLET_TURING_, so
	// the orphan scan never reads another product's key as this one's.
	EnvKey string

	// The top-level compose files, relative to the root, in the order `docker
	// compose -f` takes them (JCT56): the edge, the project name and the
	// containers beside the services. Japode's is the one docker-compose.yml.
	Compose []string

	// How the platform backs a service up (JCT6). "backup-conf" is Japode's: a
	// backup.conf beside the manifest in scripts/backup-lib.sh's directive
	// grammar, compared both ways. "none" is a platform whose backup tooling reads
	// no per-service file: nothing is compared, the report says so, and a file
	// with a live writer is named as one the platform claims no handling for.
	Backup string

	// Whether this platform builds images on its own host (JCT7). False on
	// Japode, where nothing is built on the server, so a manifest's `build:` is
	// refused there; a platform that does say true has its built services
	// checked against the compose model's build and reported as built, not as
	// unpinned.
	Builds bool

	// Where the configuration template sits, relative to the root (JCT8). It is
	// what a person reads when writing the secret, so agree holds it to every
	// key the manifests declare.
	EnvExample string

	// What the machine itself must be (JCT23, host.go): timers, path modes, a
	// firewall. Empty on Japode's default, which asserts nothing about the host.
	Host Host

	// Paths under the root, files or directories, that `export` carries beside a
	// service's own files (JCT43): the scripts the host's timers run, and whatever
	// those scripts read from the tree.
	Carry []string
}

// DefaultProfile is the Japode platform's layout, and what a root with no
// jcloud.yml is read as.
func DefaultProfile() *Profile {
	return &Profile{
		Manifest:        "services/{name}/japode.yml",
		RoutePath:       "caddy/sites/{name}.caddy",
		RouteKind:       "caddy",
		ContainerPrefix: "japode-",
		ImageVar:        "{NAME}_IMAGE",
		PinFile:         ".deploy-state/images.env",
		Deploy:          "DEPLOY_SERVICE={name} DEPLOY_IMAGE={image} bash scripts/deploy.sh {name}",
		Addon:           "addons/{type}/addon.yml",
		VolumeName:      "{name}-{volume}",
		EnvKey:          "{prefix}{var}",
		Compose:         []string{"docker-compose.yml"},
		Backup:          "backup-conf",
		EnvExample:      ".env.example",
	}
}

// backupKinds is every way of backing up this build can compare against.
var backupKinds = []string{"backup-conf", "none"}

// profileFile is jcloud.yml as written. Pointers, because an empty container
// prefix is a value a platform can mean (containers named by their short name
// alone), and it must not read as "left out".
type profileFile struct {
	Manifest   *string `yaml:"manifest"`
	ServiceDir *string `yaml:"service_dir"`
	Route      *struct {
		Path *string `yaml:"path"`
		Kind *string `yaml:"kind"`
	} `yaml:"route"`
	ContainerPrefix *string   `yaml:"container_prefix"`
	ImageVar        *string   `yaml:"image_var"`
	PinFile         *string   `yaml:"pin_file"`
	Deploy          *string   `yaml:"deploy"`
	Addon           *string   `yaml:"addon"`
	VolumeName      *string   `yaml:"volume_name"`
	EnvKey          *string   `yaml:"env_key"`
	Compose         []string  `yaml:"compose"`
	Backup          *string   `yaml:"backup"`
	Builds          *bool     `yaml:"builds"`
	EnvExample      *string   `yaml:"env_example"`
	Host            *hostFile `yaml:"host"`
	Carry           []string  `yaml:"carry"`
}

// routeKinds is every route grammar this build can read: Caddy through `caddy
// adapt` (route_json.go), nginx through `nginx -T` (route_nginx.go, JCT3).
var routeKinds = []string{"caddy", "nginx"}

// LoadProfile reads root/jcloud.yml, or answers the Japode layout when there is
// none. Any other read failure is an error: a profile that exists and cannot be
// read is not a platform that has none.
func LoadProfile(root string) (*Profile, error) {
	data, err := os.ReadFile(filepath.Join(root, ProfileFile))
	if errors.Is(err, os.ErrNotExist) {
		return DefaultProfile(), nil
	}
	if err != nil {
		return nil, err
	}
	return ParseProfile(data)
}

// ParseProfile reads one jcloud.yml and refuses it whole when anything in it is
// wrong. KnownFields for the manifest's reason: a misspelt key would leave the
// Japode value standing, and every check would then report the platform's real
// files as missing, which reads as drift rather than as a typo here.
func ParseProfile(data []byte) (*Profile, error) {
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	var f profileFile
	// An empty file says nothing, which is the same as saying every default.
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", ProfileFile, err)
	}

	p := DefaultProfile()
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&p.Manifest, f.Manifest)
	set(&p.ServiceDirTmpl, f.ServiceDir)
	if f.Route != nil {
		set(&p.RoutePath, f.Route.Path)
		set(&p.RouteKind, f.Route.Kind)
	}
	set(&p.ContainerPrefix, f.ContainerPrefix)
	set(&p.ImageVar, f.ImageVar)
	set(&p.PinFile, f.PinFile)
	set(&p.Deploy, f.Deploy)
	set(&p.Addon, f.Addon)
	set(&p.VolumeName, f.VolumeName)
	set(&p.EnvKey, f.EnvKey)
	if f.Compose != nil {
		p.Compose = f.Compose
	}
	set(&p.Backup, f.Backup)
	set(&p.EnvExample, f.EnvExample)
	if f.Builds != nil {
		p.Builds = *f.Builds
	}
	if f.Host != nil {
		p.Host = f.Host.host()
	}
	p.Carry = f.Carry

	if problems := p.Validate(); len(problems) > 0 {
		return nil, fmt.Errorf("%s: %s", ProfileFile, strings.Join(problems, "; "))
	}
	return p, nil
}

// Validate returns every problem at once, for Manifest.Validate's reason.
func (p *Profile) Validate() []string {
	var out []string
	bad := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	relative := func(key, value string) bool {
		switch {
		case value == "":
			bad("%s is empty", key)
		case filepath.IsAbs(value) || path.IsAbs(value):
			bad("%s is %q, and a path here is relative to the platform root", key, value)
		case strings.Split(path.Clean(filepath.ToSlash(value)), "/")[0] == "..":
			bad("%s is %q, which leaves the platform root", key, value)
		default:
			return true
		}
		return false
	}

	// The manifest template is read in both directions: forwards to find one
	// service's file, backwards to say which service a file found by the glob
	// belongs to. Both need {name} exactly once and no other wildcard.
	//
	// Or it is one literal path (JCT44): a platform of one service, whose name is
	// read from the manifest's own name:. Only that shape may leave the root, to
	// the repository holding a jcloud/ folder, so a typo in an ordinary template
	// still reads as one; its compose file then sits where service_dir says.
	switch {
	case p.singleManifest():
		switch {
		case p.Manifest == "":
			bad("manifest is empty")
		case filepath.IsAbs(p.Manifest) || path.IsAbs(p.Manifest):
			bad("manifest is %q, and a path here is relative to the platform root", p.Manifest)
		case strings.ContainsAny(p.Manifest, "*?["):
			bad("manifest is %q, and a single manifest is one file, not a pattern", p.Manifest)
		case p.ServiceDirTmpl == "" && !inRoot(filepath.Dir(p.Manifest)):
			bad("manifest is %q, outside the root, so service_dir has to say where its compose file and backup.conf sit", p.Manifest)
		}
	case relative("manifest", p.Manifest):
		switch {
		case strings.Count(p.Manifest, "{name}") != 1:
			bad("manifest is %q and has to name {name} exactly once", p.Manifest)
		case strings.ContainsAny(p.Manifest, "*?["):
			bad("manifest is %q, and {name} is its only wildcard", p.Manifest)
		}
	}
	if p.ServiceDirTmpl != "" {
		relative("service_dir", p.ServiceDirTmpl)
	}
	// A Caddy route is one file per service, read for its {$SVC_HOSTS:…} source.
	// An nginx edge is usually one configuration for every host, and only its
	// `nginx -T` output is read, so its path names where that lives and nothing more.
	if relative("route.path", p.RoutePath) && p.RouteKind == "caddy" && !strings.Contains(p.RoutePath, "{name}") {
		bad("route.path is %q and does not name {name}, so every service would share one route", p.RoutePath)
	}
	known := false
	for _, k := range routeKinds {
		known = known || p.RouteKind == k
	}
	if !known {
		bad("route.kind is %q, and this build reads %s", p.RouteKind, strings.Join(routeKinds, ", "))
	}
	if !contains(backupKinds, p.Backup) {
		bad("backup is %q, and this build knows %s", p.Backup, strings.Join(backupKinds, ", "))
	}
	if !strings.Contains(p.ImageVar, "{NAME}") {
		bad("image_var is %q and does not name {NAME}, so every service would pin one variable", p.ImageVar)
	}
	relative("pin_file", p.PinFile)
	relative("env_example", p.EnvExample)
	if strings.TrimSpace(p.Deploy) == "" {
		bad("deploy is empty")
	}
	if relative("addon", p.Addon) && !strings.Contains(p.Addon, "{type}") {
		bad("addon is %q and does not name {type}, so every need would read one provider", p.Addon)
	}
	for _, c := range p.Carry {
		relative("carry", c)
	}
	if len(p.Compose) == 0 {
		bad("compose is empty, and the platform's top-level compose file is where its edge and project name are")
	}
	for i, c := range p.Compose {
		if relative("compose", c) && contains(p.Compose[:i], c) {
			bad("compose names %q twice", c)
		}
	}
	out = append(out, p.validateVolumeName()...)
	out = append(out, p.validateEnvKey()...)
	return append(out, p.Host.validate()...)
}

// volumeWordRE is every {word} a template carries.
var volumeWordRE = regexp.MustCompile(`\{[^{}]*\}`)

// validateVolumeName holds volume_name to the words it can be given (JCT53). Two
// volumes of one service must not derive one name, so {volume} is required; two
// services must not either, so one spelling of the name is.
func (p *Profile) validateVolumeName() []string {
	var out []string
	t := p.VolumeName
	for _, w := range volumeWordRE.FindAllString(t, -1) {
		if w != "{name}" && w != "{name_}" && w != "{volume}" && w != "{volume_}" {
			out = append(out, fmt.Sprintf("volume_name is %q and names %s, and it takes {name}, {name_}, {volume} and {volume_}", t, w))
		}
	}
	if strings.Count(t, "{volume}")+strings.Count(t, "{volume_}") != 1 {
		out = append(out, fmt.Sprintf("volume_name is %q and has to name the volume exactly once, as {volume} or {volume_}, or two volumes of a service would share one name", t))
	}
	if strings.Count(t, "{name}")+strings.Count(t, "{name_}") != 1 {
		out = append(out, fmt.Sprintf("volume_name is %q and has to name the service exactly once, as {name} or {name_}", t))
	}
	return out
}

// Volume is the compose key a service's volume is mounted from (JCT53): for a
// manifest's own service, and for each instance copy, whose name stands in for
// the short name.
func (p *Profile) Volume(service, volume string) string {
	return strings.NewReplacer(
		"{name_}", strings.ReplaceAll(service, "-", "_"),
		"{name}", service,
		"{volume_}", strings.ReplaceAll(volume, "-", "_"),
		"{volume}", volume,
	).Replace(p.VolumeName)
}

// envKeyLiteralRE is what env_key may hold between its words: the characters of a
// variable name.
var envKeyLiteralRE = regexp.MustCompile(`^[A-Z0-9_]*$`)

// validateEnvKey holds env_key to its words (JCT54). {var} exactly once, or two
// variables of a service would read one key; the text around the words is part of
// a variable name, so upper case, digits and _.
func (p *Profile) validateEnvKey() []string {
	var out []string
	t := p.EnvKey
	for _, w := range volumeWordRE.FindAllString(t, -1) {
		if w != "{prefix}" && w != "{var}" {
			out = append(out, fmt.Sprintf("env_key is %q and names %s, and it takes {prefix} and {var}", t, w))
		}
	}
	if strings.Count(t, "{var}") != 1 {
		out = append(out, fmt.Sprintf("env_key is %q and has to name {var} exactly once, or two variables would read one key", t))
	}
	if !envKeyLiteralRE.MatchString(volumeWordRE.ReplaceAllString(t, "")) {
		out = append(out, fmt.Sprintf("env_key is %q, and outside its words a key is upper case, digits and _", t))
	}
	return out
}

// EnvKeyOf spells the configuration key of a variable named name under prefix.
func (p *Profile) EnvKeyOf(prefix, name string) string {
	return strings.NewReplacer("{prefix}", prefix, "{var}", name).Replace(p.EnvKey)
}

// ManifestPath is where one service's manifest sits, relative to the root. A
// single manifest (JCT44) is that path whatever the name, and may leave the root.
func (p *Profile) ManifestPath(name string) string {
	return filepath.FromSlash(strings.ReplaceAll(p.Manifest, "{name}", name))
}

// singleManifest is whether the manifest is one literal path rather than a
// template (JCT44): a platform of one service.
func (p *Profile) singleManifest() bool {
	return !strings.Contains(p.Manifest, "{name}")
}

// ManifestOutside is whether the manifest sits outside the root (JCT44).
func (p *Profile) ManifestOutside() bool {
	return !inRoot(p.Manifest)
}

// inRoot is whether a relative path stays under the root.
func inRoot(rel string) bool {
	clean := path.Clean(filepath.ToSlash(rel))
	return clean != ".." && !strings.HasPrefix(clean, "../") && !path.IsAbs(clean)
}

// ServiceDir is where a service's compose file and its backup.conf are read
// from: service_dir when the platform names one (JCT44), and otherwise the
// directory beside its manifest.
func (p *Profile) ServiceDir(name string) string {
	if p.ServiceDirTmpl != "" {
		return filepath.FromSlash(strings.ReplaceAll(p.ServiceDirTmpl, "{name}", name))
	}
	return filepath.Dir(p.ManifestPath(name))
}

// OwnsServiceDir is whether each service has a directory of its own, which
// export then carries whole: a template with {name} in it, or a single manifest's
// platform, which has one service.
func (p *Profile) OwnsServiceDir() bool {
	// The root itself is never one service's: carrying it whole carries the tree.
	if path.Clean(filepath.ToSlash(p.ServiceDir(""))) == "." {
		return false
	}
	if p.singleManifest() {
		return true
	}
	if p.ServiceDirTmpl != "" {
		return strings.Contains(p.ServiceDirTmpl, "{name}")
	}
	return strings.Contains(path.Dir(p.Manifest), "{name}")
}

// Services finds every manifest under root and answers the service each one is,
// sorted, so a report reads in the same order on every run. The name comes from
// the template and not from the directory, so a layout that does not put {name}
// in a directory of its own is read the same way. ManifestPath turns a name back
// into its file. A single manifest (JCT44) is read for its own name:, and is no
// service at all when it is not there.
func (p *Profile) Services(root string) ([]string, error) {
	if p.singleManifest() {
		data, err := os.ReadFile(filepath.Join(root, p.ManifestPath("")))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var named struct {
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal(data, &named); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.ToSlash(p.Manifest), err)
		}
		if named.Name == "" {
			return nil, fmt.Errorf("%s: names no service (name:), and a single manifest is read for its name", filepath.ToSlash(p.Manifest))
		}
		return []string{named.Name}, nil
	}
	glob := filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(p.Manifest, "{name}", "*")))
	found, err := filepath.Glob(glob)
	if err != nil {
		return nil, err
	}
	before, after, _ := strings.Cut(path.Clean(p.Manifest), "{name}")
	var names []string
	for _, file := range found {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(rel, before), after))
	}
	sort.Strings(names)
	return names, nil
}

// RouteFile is one service's route source, relative to the root.
func (p *Profile) RouteFile(name string) string {
	return filepath.FromSlash(strings.ReplaceAll(p.RoutePath, "{name}", name))
}

// Container is what container_name reads for a service or a need's derived name.
func (p *Profile) Container(name string) string {
	return p.ContainerPrefix + name
}

// ImageVarOf is the variable the deploy pins this manifest's image in.
func (p *Profile) ImageVarOf(m *Manifest) string {
	return strings.ReplaceAll(p.ImageVar, "{NAME}", m.SCREAM())
}

// AddonFile is where the provider of a need's type sits, relative to the root.
func (p *Profile) AddonFile(typ string) string {
	return filepath.FromSlash(strings.ReplaceAll(p.Addon, "{type}", typ))
}

// DeployCommand is the deploy's own arguments for one service and one image,
// printed and never run.
func (p *Profile) DeployCommand(name, image string) string {
	return strings.NewReplacer("{name}", name, "{image}", image).Replace(p.Deploy)
}
