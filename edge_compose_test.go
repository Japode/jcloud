package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// JCT56: the top-level compose files are where jcloud.yml's compose: says, and a
// second one is an overlay. The shape is Viglet Cloud's: both under docker/, the
// client copies in the second.

const splitCompose = "compose: [docker/docker-compose.yml, docker/docker-compose.clients.yml]\n"

func splitTree(t *testing.T) string {
	t.Helper()
	return layTree(t, map[string]string{
		ProfileFile:                         splitCompose,
		"services/paste/japode.yml":         fixtureManifest,
		"docker/nginx.conf":                 "events {}\n",
		"docker/docker-compose.yml":         "name: platform\nservices:\n  edge:\n    image: nginx:1\n    volumes:\n      - ./nginx.conf:/etc/nginx/nginx.conf:ro\n",
		"docker/docker-compose.clients.yml": "services:\n  paste-acme:\n    image: ghcr.io/x/paste:1\n  edge:\n    container_name: platform-edge\n",
	})
}

func TestTheDefaultComposeIsTheRootFile(t *testing.T) {
	prof := DefaultProfile()
	if !reflect.DeepEqual(prof.Compose, []string{"docker-compose.yml"}) || prof.ProjectDir() != "." {
		t.Fatalf("got %v in %q", prof.Compose, prof.ProjectDir())
	}
	if got := prof.ComposeArgs("/srv"); !reflect.DeepEqual(got, []string{"-f", filepath.Join("/srv", "docker-compose.yml")}) {
		t.Fatalf("got %v", got)
	}
}

func TestASecondComposeFileIsAnOverlay(t *testing.T) {
	root := splitTree(t)
	prof, err := LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := readEdgeCompose(root, prof)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := ec.project(); err != nil || name != "platform" {
		t.Fatalf("project: %q, %v", name, err)
	}
	if edge := ec.Services["edge"]; edge == nil || edge.Image != "nginx:1" || edge.ContainerName != "platform-edge" {
		t.Fatalf("the overlay's key joins the first file's service, got %+v", edge)
	}
	// A bind mount is relative to the project directory, the first file's.
	if got := edgeMounts(root, prof); !reflect.DeepEqual(got, []string{"docker/nginx.conf"}) {
		t.Fatalf("mounts: got %v", got)
	}
	if prof.ProjectDir() != "docker" {
		t.Fatalf("project dir: got %q", prof.ProjectDir())
	}

	// And survey declares a container only the second file holds.
	d, err := DeclaredIn(root)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(d.Others, "paste-acme") || !contains(d.Others, "edge") {
		t.Fatalf("others: got %v", d.Others)
	}
}

func TestAListedComposeFileThatIsMissingIsNamed(t *testing.T) {
	root := layTree(t, map[string]string{
		ProfileFile:                 splitCompose,
		"docker/docker-compose.yml": "name: platform\nservices: {}\n",
	})
	prof, err := LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readEdgeCompose(root, prof); err == nil || !strings.Contains(err.Error(), "docker/docker-compose.clients.yml: no such file") {
		t.Fatalf("got %v", err)
	}
}

func TestABadComposeListIsRefused(t *testing.T) {
	for _, c := range []struct{ yml, want string }{
		{"compose: []\n", "compose is empty"},
		{"compose: [a.yml, a.yml]\n", "compose names \"a.yml\" twice"},
		{"compose: [/srv/docker-compose.yml]\n", "relative to the platform root"},
		{"compose: [../docker-compose.yml]\n", "leaves the platform root"},
	} {
		if _, err := ParseProfile([]byte(c.yml)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", strings.TrimSpace(c.yml), c.want, err)
		}
	}
}
