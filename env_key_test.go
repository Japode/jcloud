package main

import (
	"reflect"
	"strings"
	"testing"
)

// JCT54: env_key spells a variable's key, env_prefix says which keys are the
// service's. Viglet Cloud reads TURING_URL from VIGLET_TURING_URL under one
// platform prefix, so it spells VIGLET_{var} and owns VIGLET_TURING_.

func envKeyProfile(t *testing.T, template string) *Profile {
	t.Helper()
	prof, err := ParseProfile([]byte("env_key: \"" + template + "\"\nroute: {kind: nginx, path: nginx.conf}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return prof
}

func TestTheDefaultEnvKeyIsPrefixAndName(t *testing.T) {
	m, err := Parse([]byte(fixtureManifest))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.EnvKey(DefaultProfile(), EnvVar{Name: "SITE_URL"}); got != "PASTE_SITE_URL" {
		t.Fatalf("got %q", got)
	}
}

func TestAPlatformPrefixedKeyIsNotAnotherProductsOrphan(t *testing.T) {
	prof := envKeyProfile(t, "VIGLET_{var}")
	turing := &Manifest{Name: "turing", EnvPrefixDecl: "VIGLET_TURING_", Env: []EnvVar{{Name: "TURING_URL"}}}
	if got := turing.EnvKey(prof, turing.Env[0]); got != "VIGLET_TURING_URL" {
		t.Fatalf("got %q", got)
	}
	if required, _ := RequiredEnv(prof, turing); !reflect.DeepEqual(required, []string{"VIGLET_TURING_URL"}) {
		t.Fatalf("required: got %v", required)
	}
	if p := turing.agreeEnvKeys(prof); len(p) != 0 {
		t.Fatalf("got:\n  %s", strings.Join(p, "\n  "))
	}
	// The other products' keys and the platform's own are outside VIGLET_TURING_.
	example := "VIGLET_TURING_URL=a\nVIGLET_SHIO_URL=b\nVIGLET_BACKUP_BUCKET=c\n"
	if p := turing.agreeEnvExample(prof, nil, ".env.example", example); len(p) != 0 {
		t.Fatalf("got:\n  %s", strings.Join(p, "\n  "))
	}
	// One of turing's own that nothing declares still is an orphan.
	if p := strings.Join(turing.agreeEnvExample(prof, nil, ".env.example", example+"VIGLET_TURING_GONE=d\n"), "\n"); !strings.Contains(p, "VIGLET_TURING_GONE= is not declared") {
		t.Fatalf("got:\n%s", p)
	}
}

// A key spelled outside the manifest's own prefix is one the orphan scan can never
// see, so agree refuses it, and the compose model is asked for the spelled key.
func TestAKeyOutsideItsPrefixIsRefused(t *testing.T) {
	prof := envKeyProfile(t, "VIGLET_{prefix}{var}")
	m, err := Parse([]byte(fixtureManifest))
	if err != nil {
		t.Fatal(err)
	}
	if p := strings.Join(m.agreeEnvKeys(prof), "\n"); !strings.Contains(p, "SITE_URL is set by VIGLET_PASTE_SITE_URL, outside the prefix PASTE_") {
		t.Fatalf("got:\n%s", p)
	}
	model, err := parseComposeModel([]byte(fixtureModel))
	if err != nil {
		t.Fatal(err)
	}
	if p := strings.Join(m.agreeComposeModel(model, nil, prof), "\n"); !strings.Contains(p, "does not read ${VIGLET_PASTE_SITE_URL}") {
		t.Fatalf("got:\n%s", p)
	}
}

func TestABadEnvKeyIsRefused(t *testing.T) {
	for _, c := range []struct{ template, want string }{
		{"{prefix}{name}", "names {name}"},
		{"VIGLET_", "{var} exactly once"},
		{"{var}_{var}", "{var} exactly once"},
		{"viglet_{var}", "upper case, digits and _"},
	} {
		_, err := ParseProfile([]byte("env_key: \"" + c.template + "\"\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.template, c.want, err)
		}
	}
}
