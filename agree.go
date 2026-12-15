// Does the manifest agree with the files that are actually deployed?
//
// This is the half of JC28 that closes its symptom. The port a service listens on
// is written in three places — `expose:` in its compose file, `reverse_proxy
// name:port` in its route, and the healthcheck that probes it — and `docker compose
// config` and `caddy validate` both pass with a route aimed at a port nothing is
// listening on. Neither tool compares the three, because neither knows they are
// meant to be the same number.
//
// docs/JCLOUD.md's answer is to render all three from the manifest, which makes the
// disagreement unrepresentable rather than checked. That is the better end state and
// it is not what this file does, for one reason worth writing down: the three files
// carry 67 lines of comment between them — why the X-Forwarded-For line stays
// despite `caddy validate` warning it is unnecessary, what the rate-limit bucket
// has to do with it, why the log paths differ — and the manifest has nowhere to put
// any of it. A generator that emits a "do not edit" header in place of that prose
// destroys the reasoning this repository exists to keep. So: check now, render when
// the manifest can carry the prose too.
//
// Everything here is read-only and textual. It parses no YAML beyond the manifest
// and no Caddyfile grammar: it asserts that specific facts appear, because a
// half-understood parse of a file another tool owns is a second grammar to keep in
// step. What it cannot see it says nothing about rather than guessing.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Agree reports every disagreement between the manifest and the files beside it.
// root is the repository root; the manifest's own directory is derived from name,
// because that convention is the schema's and not a caller's to vary.
func (m *Manifest) Agree(root string) []string {
	return m.AgreeWith(root, nil)
}

// AgreeWith is Agree with Caddy's adapted configuration in hand. Without it the
// route's meaning is unchecked and said so, rather than checked weakly: the
// substring comparison that used to stand in for it passed on a commented-out
// route (JC33), and a check that can be satisfied by a comment is worse than one
// that says it did not run.
//
// Where each file sits is the platform's to say, in jcloud.yml at the root
// (profile.go); a root without one is read with the Japode layout. A profile that
// cannot be read is the one answer, because every path below would come from it.
func (m *Manifest) AgreeWith(root string, adaptedConfig []byte) []string {
	return m.AgreeFrom(root, AgreeInputs{Routes: adaptedConfig})
}

// AgreeInputs is what the platform's script produced with the edge's and
// compose's own tools: the route configuration (`caddy adapt` JSON or `nginx -T`)
// and the resolved compose model (compose_model.go). Each is optional, and an
// absent one is said rather than assumed.
type AgreeInputs struct {
	Routes  []byte
	Compose []byte
}

// AgreeFrom is AgreeWith with every input the platform's script produced.
func (m *Manifest) AgreeFrom(root string, in AgreeInputs) []string {
	problems, _ := m.AgreeReport(root, in)
	return problems
}

// AgreeReport is AgreeFrom with the notes too: what the report says without
// refusing, such as a comparison the platform's profile switched off (JCT6).
func (m *Manifest) AgreeReport(root string, in AgreeInputs) (problems, notes []string) {
	prof, err := LoadProfile(root)
	if err != nil {
		return []string{err.Error()}, nil
	}
	return m.AgreeIn(root, prof, in)
}

// AgreeIn is AgreeReport with the platform's profile already read.
func (m *Manifest) AgreeIn(root string, prof *Profile, in AgreeInputs) ([]string, []string) {
	adaptedConfig := in.Routes
	var p []string
	bad := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }

	// A file is named in the report as the profile spells it, with slashes, on every
	// OS (JCT30): the Windows build printed the same report in two spellings, so a
	// script or an annotation matching a path saw a different string by who ran it.
	// The PathError's own path is the absolute native one and is dropped; its reason
	// is what is left to say.
	read := func(rel string) (string, bool) {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			var pe *fs.PathError
			if errors.As(err, &pe) {
				err = pe.Err
			}
			bad("%s: %v", filepath.ToSlash(rel), err)
			return "", false
		}
		return string(data), true
	}

	// The providers first: what a need means is in addons/<type>/addon.yml, and
	// both the compose comparison and the backup.conf one ask it. Resolved once so
	// a type nobody provides is reported once rather than by every check that
	// would have consulted it.
	needs, problems := m.resolveNeeds(root, prof)
	p = append(p, problems...)

	// A tcp probe needs no path (JCT20), but a Caddy edge probes the upstream
	// itself with health_uri, and that asks one.
	if m.Health.Probe == "tcp" && m.Health.Path == "" && prof.RouteKind == "caddy" && len(m.Routes) > 0 {
		bad("health.path: is missing — a tcp probe asks none, and a Caddy edge's health_uri does")
	}
	if m.Build != "" && !prof.Builds {
		bad("build: %s — this platform builds nothing on its host, and jcloud.yml does not say builds: true; name the published image instead (JCT7)", m.Build)
	}

	// The resolved model when the platform supplied one, and the per-service
	// file's text otherwise (compose_model.go says why the first is the one to
	// want, JCT4).
	svcDir := prof.ServiceDir(m.Name)
	var model *composeModel
	if len(in.Compose) > 0 {
		var err error
		if model, err = parseComposeModel(in.Compose); err != nil {
			bad("compose: %v", err)
		} else {
			p = append(p, m.agreeComposeModel(model, needs, prof)...)
		}
	} else if compose, ok := read(filepath.Join(svcDir, "docker-compose.yml")); ok {
		at := filepath.ToSlash(filepath.Join(svcDir, "docker-compose.yml"))
		p = append(p, m.agreeCompose(at, compose, prof)...)
		p = append(p, m.agreeNeeds(at, compose, needs, prof)...)
	}
	routeRel := filepath.ToSlash(prof.RouteFile(m.Name))
	// Only Caddy's source is read. Whether the address block reads {$SVC_HOSTS:…}
	// is a fact about that file, and `caddy adapt` has already resolved it away
	// into the default it carries. An nginx edge states its hosts in server_name,
	// which the configuration below already carries (JCT3).
	if prof.RouteKind == "caddy" {
		if route, ok := read(prof.RouteFile(m.Name)); ok {
			p = append(p, m.agreeRouteSource(routeRel, route)...)
		}
	}
	parse, produce := parseAdapted, "scripts/check-jcloud.sh runs `caddy adapt` and passes it"
	if prof.RouteKind == "nginx" {
		parse, produce = parseNginxRoutes, "the platform's script runs `nginx -T` and passes it with --routes"
	}
	var byHost map[string]*proxy
	switch {
	// len and not nil: an empty file is as much "nobody adapted this" as a nil
	// slice is, and handing "" to the parser reports a malformed config for what
	// is really a missing one.
	case len(adaptedConfig) == 0:
		bad("%s: the %s configuration was not supplied, so what this route means is unchecked — %s", routeRel, prof.RouteKind, produce)
	default:
		var err error
		if byHost, err = parse(adaptedConfig); err != nil {
			bad("%s: %v", routeRel, err)
			byHost = nil
		} else {
			p = append(p, m.agreeRouteJSON(routeRel, byHost)...)
		}
	}
	others := m.siblings(root, prof)
	var notes []string
	// The copies a platform renders per client (JCT9) are in the model and only
	// there; without it they are said to be unchecked, not passed over.
	switch {
	case m.Instances == nil:
	case model == nil:
		notes = append(notes, fmt.Sprintf("instances: %s copies are found in the compose model, and --compose was not given, so none was checked", m.Instances.Service))
	default:
		ip, inotes := m.agreeInstances(model, byHost, needs, prof, others)
		p, notes = append(p, ip...), append(notes, inotes...)
	}
	if prof.Backup == "none" {
		notes = append(notes, m.unbackedNotes(needs)...)
	} else {
		// backup.conf is optional: a service with no volume needing special
		// treatment declares none and has no file. Absent with nothing to say is
		// agreement.
		confRel := filepath.ToSlash(filepath.Join(svcDir, "backup.conf"))
		conf, err := os.ReadFile(filepath.Join(root, svcDir, "backup.conf"))
		switch {
		case err == nil:
			p = append(p, m.agreeBackupConf(confRel, string(conf), needs, prof)...)
		case m.wantsBackupConf(needs):
			bad("%s: the manifest declares sqlite or exclude paths, or a need whose provider asks for a directive, and this file is not there", confRel)
		}
	}
	p = append(p, m.agreeEnvKeys(prof)...)
	if env, ok := read(prof.EnvExample); ok {
		p = append(p, m.agreeEnvExample(prof, others, filepath.ToSlash(prof.EnvExample), env)...)
	}
	p = append(p, m.agreeShared(others)...)
	return p, notes
}

// unbackedNotes is what `backup: none` still says (JCT6). The platform's backup
// tooling reads no per-service file, so nothing is compared — and that is said
// rather than passed in silence. What is true under every kind is that a sqlite
// file, or a database a need's addon asks a directive for, has a live writer, and
// a byte-for-byte copy of it may not restore. Each is named as a file the platform
// claims no handling for. Notes and not problems: the platform may well handle it,
// in a script jcloud cannot read.
func (m *Manifest) unbackedNotes(needs []resolvedNeed) []string {
	notes := []string{"backup not compared: jcloud.yml says backup: none, so no per-service file states how this service is backed up"}
	for _, v := range m.Volumes {
		for _, f := range v.SQLite {
			notes = append(notes, fmt.Sprintf("volumes[%s] holds sqlite %s, a file with a live writer, and the platform claims no handling for it", v.Name, f))
		}
	}
	for _, n := range needs {
		if n.addon != nil && n.addon.Volume.Backup != "" {
			notes = append(notes, fmt.Sprintf("needs[%s] is a %s database whose addon asks for `%s`, a live writer, and the platform claims no handling for it",
				n.need.Name, n.need.Type, n.addon.Volume.Backup))
		}
	}
	return notes
}

// From the first line matching re to the end, or the whole thing when nothing
// matches — an absence is reported by the assertion that was looking, not by this
// silently narrowing to nothing.
func firstFrom(body, re string) string {
	if loc := regexp.MustCompile(re).FindStringIndex(body); loc != nil {
		return body[loc[0]:]
	}
	return body
}

func (m *Manifest) wantsBackupConf(needs []resolvedNeed) bool {
	for _, v := range m.Volumes {
		if len(v.SQLite) > 0 || len(v.Exclude) > 0 {
			return true
		}
	}
	for _, n := range needs {
		if n.owned() && n.addon.Volume.Backup != "" {
			return true
		}
	}
	return false
}

// SCREAM is the manifest's short name as the variable prefix the deploy already
// uses — scripts/deploy.sh's image_var() computes the same thing, and two spellings
// of one rule is the drift this exists to remove.
func (m *Manifest) SCREAM() string {
	return strings.ToUpper(strings.ReplaceAll(m.Name, "-", "_"))
}

// EnvPrefix is what this service's configuration keys start with: `env_prefix:`
// when the manifest declares one (JCT8), and SCREAM plus `_` when it does not. A
// platform that spells its keys `VIGLET_TURING_*` declares the prefix rather than
// renaming the service to fit a derivation.
func (m *Manifest) EnvPrefix() string {
	if m.EnvPrefixDecl != "" {
		return m.EnvPrefixDecl
	}
	return m.SCREAM() + "_"
}

// EnvKey is the configuration key a variable is set by: the profile's env_key
// spelling of the prefix and its name (JCT54), or its bare name when it is shared —
// one key several services read, such as OPENAI_API_KEY (JCT8). Every check that
// names a key asks this, so the rule is written once.
func (m *Manifest) EnvKey(prof *Profile, e EnvVar) string {
	if e.Shared {
		return e.Name
	}
	if e.Key != "" {
		return e.Key // spelled out in the manifest (JCT58)
	}
	if prof == nil {
		prof = DefaultProfile()
	}
	return prof.EnvKeyOf(m.EnvPrefix(), e.Name)
}

// agreeEnvKeys refuses a variable whose spelled key falls outside the manifest's own
// prefix (JCT54). The orphan scan reads only keys under that prefix, so such a key
// could leave .env.example and nothing would ever say so.
func (m *Manifest) agreeEnvKeys(prof *Profile) []string {
	var p []string
	prefix := m.EnvPrefix()
	for _, e := range m.Env {
		if e.Shared || e.Value != nil {
			continue
		}
		if key := m.EnvKey(prof, e); !strings.HasPrefix(key, prefix) {
			p = append(p, fmt.Sprintf("env: %s is set by %s, outside the prefix %s, so a key it leaves behind is never found — declare env_prefix so env_key spells it inside", e.Name, key, prefix))
		}
	}
	return p
}

// The variable an address block reads its hosts from. The log field is what
// separates two routes on one service, so a manifest with one route spells it
// `<SVC>_HOSTS` and a second route called `content` spells it
// `<SVC>_CONTENT_HOSTS`.
//
// Derived here once because three checks ask for it — the route's source, the
// .env.example entry, and the scan for keys nothing declares — and three copies of
// one rule is the drift the whole comparison exists to end.
func (m *Manifest) hostsVar(r Route) string {
	if r.Log == "" || r.Log == "access" {
		return m.EnvPrefix() + "HOSTS"
	}
	return m.EnvPrefix() + strings.ToUpper(r.Log) + "_HOSTS"
}

// hostsKeys is every hosts variable the configuration has to carry. Only a Caddy
// edge reads one: an nginx edge names its hosts in server_name, so under it the key
// is one nothing reads, and requiring it would send somebody to set it (JCT3).
func (m *Manifest) hostsKeys(prof *Profile) []string {
	if prof.RouteKind != "caddy" {
		return nil
	}
	var keys []string
	for _, r := range m.Routes {
		keys = append(keys, m.hostsVar(r))
	}
	return keys
}

func (m *Manifest) agreeCompose(at, body string, prof *Profile) []string {
	var p []string
	bad := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }

	// `expose:` is a list of quoted or bare ports; the assertion is that the
	// manifest's port is among them, not that it is the only one.
	if !regexp.MustCompile(`(?m)^\s*-\s*'?"?` + fmt.Sprint(m.Port) + `'?"?\s*$`).MatchString(body) {
		bad("%s: nothing exposes port %d, which the manifest declares", at, m.Port)
	}

	switch {
	case m.Build != "":
		// Textually only that the file builds, and from a file of that name: the
		// path itself is resolved against a context, which the model (JCT4) has.
		if !strings.Contains(body, "build:") || !strings.Contains(body, path.Base(m.Build)) {
			bad("%s: nothing builds from %s, which the manifest declares", at, m.Build)
		}
	default:
		if imageVar := prof.ImageVarOf(m); !strings.Contains(body, "${"+imageVar) {
			bad("%s: the image is not ${%s}, which is what the deploy pins", at, imageVar)
		}
	}
	if want := prof.Container(m.Name); !strings.Contains(body, "container_name: "+want) {
		bad("%s: container_name is not %s, which the short name derives", at, want)
	}

	// The healthcheck has to probe the manifest's path *and* its port, because a
	// healthcheck aimed at the wrong port is the failure `docker compose config`
	// cannot see and a deploy discovers as a service that never turns healthy.
	//
	// Read from this service's own `container_name:` forward, and not from the top
	// of the file: since JC32 a compose file here can declare a second service —
	// the need's database, with a healthcheck of its own — and the first
	// `healthcheck:` in the file was then whichever of the two somebody wrote
	// first. Anchored to the line so that `japode-paste` does not match
	// `japode-paste-db`.
	own := firstFrom(body, `(?m)^\s*container_name: `+regexp.QuoteMeta(prof.Container(m.Name))+`\s*$`)
	if i := strings.Index(own, "healthcheck:"); i < 0 {
		bad("%s: no healthcheck:, so the deploy has nothing to wait on", at)
	} else {
		hc := own[i:]
		if m.Health.Path != "" && !strings.Contains(hc, m.Health.Path) {
			bad("%s: the healthcheck does not probe %s, which the manifest declares", at, m.Health.Path)
		}
		if !strings.Contains(hc, fmt.Sprint(m.Port)) {
			bad("%s: the healthcheck does not probe port %d", at, m.Port)
		}
		if m.Health.StartPeriod != "" && !strings.Contains(hc, "start_period: "+m.Health.StartPeriod) {
			bad("%s: the healthcheck's start_period is not %s", at, m.Health.StartPeriod)
		}
	}

	for _, v := range m.Volumes {
		want := prof.Volume(m.Name, v.Name)
		if !strings.Contains(body, want+":"+v.Path) {
			bad("%s: nothing mounts %s at %s", at, want, v.Path)
		}
	}

	for _, e := range m.Env {
		if !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(e.Name) + `:`).MatchString(body) {
			bad("%s: the environment does not set %s, which the manifest declares", at, e.Name)
			continue
		}
		switch {
		case e.Value != nil:
			// A fixed value is fixed here too: rendering it as ${…} would make it
			// configurable, which is the opposite of what value: means.
			if !strings.Contains(body, e.Name+": "+*e.Value) {
				bad("%s: %s is not the fixed value %q the manifest declares", at, e.Name, *e.Value)
			}
		default:
			if key := m.EnvKey(prof, e); !strings.Contains(body, "${"+key) {
				bad("%s: %s does not read ${%s}, so .env cannot set it", at, e.Name, key)
			}
		}
	}
	return p
}

// What the route's *source* has to say, as opposed to what it means. Everything
// here is about a variable reference that the adapted configuration resolves away,
// so it can only be asked of the text — and a `#` cannot fake it into passing,
// because a missing variable is what fails, not a present string.
func (m *Manifest) agreeRouteSource(at, body string) []string {
	var p []string
	for i, r := range m.Routes {
		hostsVar := m.hostsVar(r)
		if !strings.Contains(body, "{$"+hostsVar+":") {
			p = append(p, fmt.Sprintf("%s routes[%d]: no address block reads {$%s:…}, so its hosts are not settable from .env",
				at, i, hostsVar))
		}
	}
	return p
}

func (m *Manifest) agreeBackupConf(at, body string, needs []resolvedNeed, prof *Profile) []string {
	var p []string
	bad := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }

	// The volume key backup.conf names is the compose key, which volume_name derives
	// from the short name and the volume's own (JCT53) — the same derivation the
	// compose check makes.
	for _, v := range m.Volumes {
		key := prof.Volume(m.Name, v.Name)
		for _, f := range v.SQLite {
			if !hasDirective(body, "sqlite", key, f) {
				bad("%s: no `sqlite %s %s`, so a database the manifest declares would be copied byte for byte", at, key, f)
			}
		}
		for _, f := range v.Exclude {
			if !hasDirective(body, "exclude", key, f) {
				bad("%s: no `exclude %s %s`", at, key, f)
			}
		}
	}

	// A need's volume takes whichever directive its provider asks for, and that
	// directive names one word: the volume, which is also the compose service, so
	// the line that says how to copy a database says it once. Which word it is
	// belongs to the addon, because whoever writes `needs: [{type: mariadb}]` has
	// no way of knowing that a live InnoDB directory cannot be copied.
	for _, n := range needs {
		if !n.owned() || n.addon.Volume.Backup == "" {
			continue
		}
		if !hasDirective(body, n.addon.Volume.Backup, n.svc) {
			bad("%s: no `%s %s`, so the database addons/%s/addon.yml brings would be copied byte for byte, under its own writer",
				at, n.addon.Volume.Backup, n.svc, n.need.Type)
		}
	}

	// And the other direction: a line here that the manifest does not declare is a
	// fact written in one place only, which is what this check exists to end.
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if !m.declaresDirective(fields, needs, prof) {
			bad("%s: `%s` is not declared by the manifest", at, strings.Join(fields, " "))
		}
	}
	return p
}

// hasDirective is one line, whole: the directive word and every field after it.
// Variadic because a volume's directives take a path and a need's do not, and a
// second function would be one more place the field count is written down.
func hasDirective(body, kind string, want ...string) bool {
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(line)
		if len(fields) != len(want)+1 || fields[0] != kind {
			continue
		}
		same := true
		for i, w := range want {
			if fields[i+1] != w {
				same = false
				break
			}
		}
		if same {
			return true
		}
	}
	return false
}

func (m *Manifest) declaresDirective(fields []string, needs []resolvedNeed, prof *Profile) bool {
	kind, key := fields[0], fields[1]
	if len(fields) == 2 {
		for _, n := range needs {
			if n.owned() && n.addon.Volume.Backup == kind && n.svc == key {
				return true
			}
		}
		return false
	}
	return m.declares(kind, key, fields[2], prof)
}

func (m *Manifest) declares(kind, key, path string, prof *Profile) bool {
	for _, v := range m.Volumes {
		if prof.Volume(m.Name, v.Name) != key {
			continue
		}
		list := v.SQLite
		if kind == "exclude" {
			list = v.Exclude
		}
		for _, f := range list {
			if f == path {
				return true
			}
		}
	}
	return false
}

func (m *Manifest) agreeEnvExample(prof *Profile, others []*Manifest, at, body string) []string {
	var p []string
	bad := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }

	has := func(key string) bool {
		return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `=`).MatchString(body)
	}

	for _, e := range m.Env {
		key := m.EnvKey(prof, e)
		switch {
		case e.Value != nil:
			// A fixed value is not configuration. Its presence here would invite
			// somebody to set it and be ignored.
			if has(key) {
				bad("%s: %s= is here and the manifest fixes that value — it is not configurable", at, key)
			}
		case !has(key):
			bad("%s: no %s=, so nobody writing SERVICES_ENV learns the variable exists", at, key)
		}
	}

	for _, key := range m.hostsKeys(prof) {
		if !has(key) {
			bad("%s: no %s=, so the addresses this route answers for cannot be changed without editing the route", at, key)
		}
	}

	p = append(p, m.orphanEnvKeys(prof, others, at, body)...)
	return p
}

// agreeShared holds every manifest declaring a shared key to one statement of it
// (JCT8). A shared key is one line in .env.example and one value in the secret,
// so two manifests disagreeing on its default or on whether it is secret are two
// answers about one fact, and whichever the template shows is the other one wrong.
func (m *Manifest) agreeShared(others []*Manifest) []string {
	var p []string
	for _, e := range m.Env {
		if !e.Shared {
			continue
		}
		for _, o := range others {
			for _, f := range o.Env {
				if !f.Shared || f.Name != e.Name {
					continue
				}
				if deref(e.Default) != deref(f.Default) || (e.Default == nil) != (f.Default == nil) {
					p = append(p, fmt.Sprintf("env[%s]: shared, and its default is %q here and %q in %s", e.Name, deref(e.Default), deref(f.Default), o.Name))
				}
				if e.Secret != f.Secret {
					p = append(p, fmt.Sprintf("env[%s]: shared, and secret is %t here and %t in %s", e.Name, e.Secret, f.Secret, o.Name))
				}
			}
		}
	}
	return p
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// siblings is every other manifest the platform declares, parsed. One that will
// not parse is passed over: it is `check`'s to report, under its own name.
func (m *Manifest) siblings(root string, prof *Profile) []*Manifest {
	names, err := prof.Services(root)
	if err != nil {
		return nil
	}
	var out []*Manifest
	for _, name := range names {
		if name == m.Name {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, prof.ManifestPath(name)))
		if err != nil {
			continue
		}
		if o, err := Parse(data); err == nil {
			out = append(out, o)
		}
	}
	return out
}

// The other direction, which backup.conf has had all along and this did not: a key
// carrying this service's prefix that the manifest does not declare.
//
// It matters because .env.example is what a person reads when writing SERVICES_ENV.
// A variable removed from a service leaves its key behind, and an orphan there is
// worse than an absence — it looks deliberate, so somebody sets it and nothing
// reads it.
//
// Scoped to this service's own prefix. A manifest knows what it declares and
// nothing about what any other service or the edge does, so `ACME_EMAIL` and
// `BACKUP_*` are not its business. The prefix ends in `_`, so `SKILL_` is not a
// prefix of `SKILLGIST_HOSTS`. But one prefix can hold another — `SKILL_` holds
// `SKILL_GIST_`, and a declared `VIGLET_TURING_` holds `VIGLET_TURING_DEMO_`
// (JCT8) — so a key under a longer prefix another manifest owns is that
// manifest's, and not an orphan here.
func (m *Manifest) orphanEnvKeys(prof *Profile, others []*Manifest, at, body string) []string {
	var p []string

	prefix := m.EnvPrefix()
	// Every key the manifest accounts for, including the fixed ones. A fixed value
	// has no business being here and the check above already says so by name —
	// listing it as unaccounted for would report one mistake twice.
	known := map[string]bool{}
	for _, e := range m.Env {
		known[m.EnvKey(prof, e)] = true
	}
	for _, k := range m.hostsKeys(prof) {
		known[k] = true
	}
	// The variable the deploy pins the image in (JCT59): a template carrying it
	// states where the image is pinned, which is configuration this service reads.
	// A built service is pinned by nothing, so there it is still an orphan.
	if m.Build == "" {
		known[prof.ImageVarOf(m)] = true
	}
	theirs := func(key string) bool {
		for _, o := range others {
			if op := o.EnvPrefix(); len(op) > len(prefix) && strings.HasPrefix(key, op) {
				return true
			}
		}
		return false
	}

	key := regexp.MustCompile(`^([A-Z][A-Z0-9_]*)=`)
	for _, line := range strings.Split(body, "\n") {
		match := key.FindStringSubmatch(line)
		if match == nil || !strings.HasPrefix(match[1], prefix) || known[match[1]] || theirs(match[1]) {
			continue
		}
		p = append(p, fmt.Sprintf("%s: %s= is not declared by the manifest — a key nobody reads is an invitation to set it", at, match[1]))
	}
	return p
}
