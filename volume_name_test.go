package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// JCT53: volume_name in jcloud.yml spells the compose key a manifest volume is
// mounted from. The default is Japode's {name}-{volume}; Viglet Cloud's live
// volumes are turing_store and, for a client copy, turing_vilt_store.

func TestTheDefaultVolumeNameIsJapodes(t *testing.T) {
	if got := DefaultProfile().Volume("paste", "data"); got != "paste-data" {
		t.Fatalf("got %q", got)
	}
}

func TestAVolumeNameTemplateSpellsTheLiveVolume(t *testing.T) {
	prof, err := ParseProfile([]byte("volume_name: \"{name_}_{volume}\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for service, want := range map[string]string{"turing": "turing_store", "turing-vilt": "turing_vilt_store"} {
		if got := prof.Volume(service, "store"); got != want {
			t.Errorf("%s: got %q, want %q", service, got, want)
		}
	}
}

// JCT57: a volume whose own name holds a - is spelled with _ under {volume_}.
func TestAVolumesOwnNameWithUnderscores(t *testing.T) {
	prof, err := ParseProfile([]byte("volume_name: \"{name_}_{volume_}\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := prof.Volume("turing-demo", "model-cache"); got != "turing_demo_model_cache" {
		t.Fatalf("got %q", got)
	}
	if got := DefaultProfile().Volume("paste", "model-cache"); got != "paste-model-cache" {
		t.Fatalf("the default is unchanged, got %q", got)
	}
}

func TestABadVolumeNameIsRefused(t *testing.T) {
	for _, c := range []struct{ template, want string }{
		{"{name}_{vol}", "names {vol}"},
		{"{name}-data", "the volume exactly once"},
		{"{volume}-{volume}-{name}", "the volume exactly once"},
		{"{name}-{volume}-{volume_}", "the volume exactly once"},
		{"store-{volume}", "name the service exactly once"},
		{"{name}-{name_}-{volume}", "name the service exactly once"},
	} {
		_, err := ParseProfile([]byte("volume_name: \"" + c.template + "\"\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.template, c.want, err)
		}
	}
}

// agreeWithVolumeName runs the Japode fixture under a jcloud.yml naming volumes
// {name_}_{volume}, with the compose model and backup.conf spelled as given.
func agreeWithVolumeName(t *testing.T, mounted string) []string {
	t.Helper()
	root := write(t, "services/paste/backup.conf", "sqlite paste-data paste.db\nexclude paste-data tmp",
		"sqlite paste_data paste.db\nexclude paste_data tmp")
	if err := os.WriteFile(filepath.Join(root, ProfileFile), []byte("volume_name: \"{name_}_{volume}\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Parse([]byte(fixtureManifest))
	if err != nil {
		t.Fatal(err)
	}
	model := strings.ReplaceAll(fixtureModel, `"source": "paste-data"`, `"source": "`+mounted+`"`)
	problems, _ := m.AgreeReport(root, AgreeInputs{Routes: []byte(fixtureAdapted), Compose: []byte(model)})
	return problems
}

func TestAgreeHoldsTheMountToTheTemplate(t *testing.T) {
	if p := agreeWithVolumeName(t, "paste_data"); len(p) != 0 {
		t.Fatalf("the live spelling should agree, got:\n  %s", strings.Join(p, "\n  "))
	}
	// The derivation the template replaced is reported, not accepted alongside it.
	if p := strings.Join(agreeWithVolumeName(t, "paste-data"), "\n"); !strings.Contains(p, "nothing mounts paste_data at /data") {
		t.Fatalf("got:\n%s", p)
	}
}

func TestACopysVolumeFollowsTheTemplate(t *testing.T) {
	root := write(t, "", "", "")
	if err := os.WriteFile(filepath.Join(root, ProfileFile), []byte("volume_name: \"{name_}_{volume}\"\nbackup: none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Parse([]byte(instancedManifest))
	if err != nil {
		t.Fatal(err)
	}
	model := strings.NewReplacer(`"source": "paste-data"`, `"source": "paste_data"`,
		`"source": "paste-acme-data"`, `"source": "paste_acme_data"`,
		`"source": "paste-globex-data"`, `"source": "paste_globex_data"`).Replace(instancedModel)
	problems, _ := m.AgreeReport(root, AgreeInputs{Routes: []byte(instancedRoutes(nil)), Compose: []byte(model)})
	if len(problems) != 0 {
		t.Fatalf("got:\n  %s", strings.Join(problems, "\n  "))
	}
}
