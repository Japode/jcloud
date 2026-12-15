package main

import (
	"strings"
	"testing"
)

// JCT55: the client copies may be gated apart from the product's own route. A
// platform gates each client's copy through its own subrequest and leaves the
// shared instance open to everyone signed in.

// gatedCopies is instancedRoutes with each named copy's route running Caddy's
// forward_auth to the given URI, in the shape gatedAdapted takes from a real run.
func gatedCopies(gates map[string]string) string {
	routes := instancedRoutes(nil)
	for client, uri := range gates {
		at := strings.Index(routes, `"paste-`+client+`.example.com"`)
		body := strings.Index(routes[at:], `{"handler":"request_body"`) + at
		routes = routes[:body] + `{"handler":"reverse_proxy",
     "handle_response":[{"match":{"status_code":[2]},"routes":[{"handle":[{"handler":"vars"}]}]}],
     "rewrite":{"method":"GET","uri":"` + uri + `"},
     "upstreams":[{"dial":"gate:8080"}]},
    ` + routes[body:]
	}
	return routes
}

func agreeGatedCopies(t *testing.T, manifest string, gates map[string]string) string {
	t.Helper()
	m, err := Parse([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	if p := m.Validate(); len(p) != 0 {
		t.Fatalf("the manifest is not valid:\n  %s", strings.Join(p, "\n  "))
	}
	problems, _ := m.AgreeReport(write(t, "", "", ""), AgreeInputs{Routes: []byte(gatedCopies(gates)), Compose: []byte(instancedModel)})
	return strings.Join(problems, "\n")
}

var copiesGated = instancedManifest + "  gate: /_client_gate\n"

func TestGatedCopiesBesideAnOpenProduct(t *testing.T) {
	both := map[string]string{"acme": "/_client_gate", "globex": "/_client_gate"}
	if p := agreeGatedCopies(t, copiesGated, both); p != "" {
		t.Fatalf("the product's route is open and each copy is gated, as declared; got:\n%s", p)
	}
}

func TestACopysGateIsComparedBothWays(t *testing.T) {
	for _, c := range []struct {
		name     string
		manifest string
		gates    map[string]string
		want     string
	}{
		{"a copy runs no gate", copiesGated, map[string]string{"globex": "/_client_gate"},
			"route paste-acme.example.com (client acme) routes[0]: the manifest declares gate: /_client_gate and the route runs none, so it is open to anyone"},
		{"a copy gated elsewhere", copiesGated, map[string]string{"acme": "/oauth2/auth", "globex": "/_client_gate"},
			"(client acme) routes[0]: the route gates through /oauth2/auth and the manifest declares gate: /_client_gate"},
		// Without instances.gate a copy is held to the route's gate, as before.
		{"no instances.gate", instancedManifest, map[string]string{"acme": "/_client_gate", "globex": "/_client_gate"},
			"(client acme) routes[0]: the route gates every request through /_client_gate and the manifest states no gate"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if p := agreeGatedCopies(t, c.manifest, c.gates); !strings.Contains(p, c.want) {
				t.Fatalf("want %q, got:\n%s", c.want, p)
			}
		})
	}
}

func TestAnInstancesGateIsAPath(t *testing.T) {
	m, err := Parse([]byte(instancedManifest + "  gate: client-gate:8080\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p := strings.Join(m.Validate(), "\n"); !strings.Contains(p, "instances.gate: \"client-gate:8080\" is not a URI path") {
		t.Fatalf("got:\n%s", p)
	}
}
