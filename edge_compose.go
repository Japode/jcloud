// The platform's top-level compose files (JCT56).
//
// The edge, the project name and every container the platform runs beside its
// services are declared in the top-level compose file. Japode keeps one at the
// root; another platform keeps it elsewhere, or splits it in two, as Viglet Cloud
// does with docker/docker-compose.yml and docker/docker-compose.clients.yml.
// jcloud.yml's compose: lists them in the order `docker compose -f` takes them, and
// every reader asks this file for what they declare together, so the list is read
// one way.
package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// edgeCompose is what the top-level compose files say together. A later file is an
// overlay, as compose reads it: its services join, its keys win, its volumes add.
type edgeCompose struct {
	Name     string
	Services map[string]*edgeService
}

type edgeService struct {
	Image         string
	ContainerName string
	Volumes       []yaml.Node
}

// edgeFile is one top-level compose file: where it sits relative to the root,
// in slashes, and its bytes.
type edgeFile struct {
	at   string
	body []byte
}

// parseEdgeCompose reads the files in order. A file absent from the set is named:
// a list that names a file nobody wrote is a typo, not a smaller platform.
func parseEdgeCompose(files []edgeFile) (*edgeCompose, error) {
	ec := &edgeCompose{Services: map[string]*edgeService{}}
	for _, f := range files {
		if f.body == nil {
			return nil, fmt.Errorf("%s: no such file", f.at)
		}
		var top struct {
			Name     string `yaml:"name"`
			Services map[string]struct {
				Image         string      `yaml:"image"`
				ContainerName string      `yaml:"container_name"`
				Volumes       []yaml.Node `yaml:"volumes"`
			} `yaml:"services"`
		}
		if err := yaml.Unmarshal(f.body, &top); err != nil {
			return nil, fmt.Errorf("%s: %w", f.at, err)
		}
		if top.Name != "" {
			ec.Name = top.Name
		}
		for name, s := range top.Services {
			svc, ok := ec.Services[name]
			if !ok {
				svc = &edgeService{}
				ec.Services[name] = svc
			}
			if s.Image != "" {
				svc.Image = s.Image
			}
			if s.ContainerName != "" {
				svc.ContainerName = s.ContainerName
			}
			svc.Volumes = append(svc.Volumes, s.Volumes...)
		}
	}
	return ec, nil
}

// readEdgeCompose reads the profile's top-level compose files from a checkout.
func readEdgeCompose(root string, prof *Profile) (*edgeCompose, error) {
	files, err := edgeComposeFiles(prof.Compose, func(at string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(at)))
	})
	if err != nil {
		return nil, err
	}
	return parseEdgeCompose(files)
}

// edgeComposeFiles fetches each listed file through read. A missing one is kept as
// nil, for parseEdgeCompose to name; any other failure is returned.
func edgeComposeFiles(list []string, read func(at string) ([]byte, error)) ([]edgeFile, error) {
	var out []edgeFile
	for _, at := range list {
		body, err := read(at)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, unwrapPath(err)
		}
		out = append(out, edgeFile{at: at, body: body})
	}
	return out, nil
}

// project is the top-level name:, which prefixes every volume docker created.
func (ec *edgeCompose) project() (string, error) {
	if ec.Name == "" {
		return "", errors.New("the top-level compose files declare no name:, so the volumes docker created cannot be named")
	}
	return ec.Name, nil
}

// ProjectDir is the directory compose resolves the files' relative paths against:
// the first file's, which is compose's own default, relative to the root.
func (p *Profile) ProjectDir() string {
	return path.Dir(p.Compose[0])
}

// ComposeArgs is a `-f` for each top-level compose file, under root.
func (p *Profile) ComposeArgs(root string) []string {
	var argv []string
	for _, at := range p.Compose {
		argv = append(argv, "-f", filepath.Join(root, filepath.FromSlash(at)))
	}
	return argv
}
