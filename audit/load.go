/*
Copyright 2026 The Mansplainetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Object is one Kubernetes object read from a manifest.
type Object struct {
	File                              string
	APIVersion, Kind, Name, Namespace string
	Body                              map[string]any

	node *yaml.Node
}

// Ref names the object the way kubectl does: deployment/web.
func (o *Object) Ref() string {
	name := o.Name
	if name == "" {
		name = Str(o.Body, "metadata", "generateName")
	}
	return strings.ToLower(o.Kind) + "/" + name
}

// Line is the line of the field at path, or of the closest parent that is
// in the file when the field is not.
func (o *Object) Line(path ...any) int {
	n, line := o.node, o.node.Line
	for _, p := range path {
		for n != nil && n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		if n == nil {
			return line
		}
		var next *yaml.Node
		switch k := p.(type) {
		case string:
			if n.Kind == yaml.MappingNode {
				for i := 0; i+1 < len(n.Content); i += 2 {
					if n.Content[i].Value == k {
						next, line = n.Content[i+1], n.Content[i].Line
					}
				}
			}
		case int:
			if n.Kind == yaml.SequenceNode && k >= 0 && k < len(n.Content) {
				next = n.Content[k]
				line = next.Line
			}
		}
		if next == nil {
			return line
		}
		n = next
	}
	return line
}

// Problem is a file or a document that could not be reviewed.
type Problem struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// Set is everything read for one review.
type Set struct {
	Files   int
	Objects []*Object
	Errors  []Problem // could not be read or parsed
	Skipped []Problem // read, but not a Kubernetes object
	// Commented is set when any of the files has a comment in it.
	Commented bool
}

// manifestExt are the files taken from a directory, as kubectl does.
var manifestExt = map[string]bool{".yaml": true, ".yml": true, ".json": true}

// Load reads manifests from files, directories and "-" (stdin). As with
// kubectl, a directory is read without its subdirectories unless recursive
// is set. A path that cannot be read is an error in the returned Set, so one
// bad file does not hide what is wrong with the others.
func Load(paths []string, recursive bool, stdin io.Reader) *Set {
	s := &Set{}
	for _, p := range paths {
		if p == "-" {
			b, err := io.ReadAll(stdin)
			s.add("stdin", b, err)
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			s.add(p, nil, err)
			continue
		}
		if !info.IsDir() {
			b, err := os.ReadFile(p)
			s.add(p, b, err)
			continue
		}
		s.addDir(p, recursive)
	}
	return s
}

func (s *Set) addDir(dir string, recursive bool) {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			s.add(p, nil, err)
			return nil
		case d.IsDir():
			if p != dir && !recursive {
				return filepath.SkipDir
			}
		case manifestExt[filepath.Ext(p)]:
			b, err := os.ReadFile(p)
			s.add(p, b, err)
		}
		return nil
	})
	if err != nil {
		s.add(dir, nil, err)
	}
}

// add parses one file into the set.
func (s *Set) add(file string, b []byte, err error) {
	s.Files++
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		s.Errors = append(s.Errors, Problem{File: file, Message: err.Error()})
		return
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			msg := oneLine(err)
			if strings.Contains(string(b), "{{") {
				msg += ` (this looks like a Helm template; render it first: helm template . | mansplainctl review -f -)`
			}
			s.Errors = append(s.Errors, Problem{File: file, Message: msg})
			return
		}
		s.Commented = s.Commented || commented(&doc)
		if len(doc.Content) == 1 {
			s.addNode(file, doc.Content[0])
		}
	}
}

// addNode adds one document, or every item of a List.
func (s *Set) addNode(file string, n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return // an empty document between separators
	}
	body, err := decode(n)
	if err != nil {
		s.Errors = append(s.Errors, Problem{File: file, Line: n.Line, Message: oneLine(err)})
		return
	}
	o := &Object{File: file, Body: body, node: n,
		APIVersion: Str(body, "apiVersion"), Kind: Str(body, "kind"),
		Name: Str(body, "metadata", "name"), Namespace: Str(body, "metadata", "namespace")}
	switch {
	case o.APIVersion == "" || o.Kind == "":
		s.Skipped = append(s.Skipped, Problem{File: file, Line: n.Line, Message: "no apiVersion and kind, so not a Kubernetes object"})
	case strings.HasPrefix(o.APIVersion, "kustomize.config.k8s.io/"):
		s.Skipped = append(s.Skipped, Problem{File: file, Line: n.Line,
			Message: "a kustomization; to review what it builds, run: kubectl kustomize <dir> | mansplainctl review -f -"})
	case o.Kind == "List" && o.APIVersion == "v1":
		for i := 0; i+1 < len(n.Content); i += 2 {
			if items := n.Content[i+1]; n.Content[i].Value == "items" && items.Kind == yaml.SequenceNode {
				for _, item := range items.Content {
					s.addNode(file, item)
				}
			}
		}
	default:
		s.Objects = append(s.Objects, o)
	}
}

// oneLine flattens the errors of the YAML library, which can span lines.
func oneLine(err error) string {
	return strings.Join(strings.Fields(strings.TrimPrefix(err.Error(), "yaml: ")), " ")
}

func commented(n *yaml.Node) bool {
	if n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" {
		return true
	}
	for _, c := range n.Content {
		if commented(c) {
			return true
		}
	}
	return false
}

// decode turns a YAML node into what the API server would see as JSON, with
// aliases and merge keys resolved.
func decode(n *yaml.Node) (map[string]any, error) {
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, err
	}
	if _, ok := v.(map[string]any); !ok {
		return nil, errors.New("not a mapping")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("cannot be written as JSON: %w", err)
	}
	var out map[string]any
	return out, json.Unmarshal(b, &out)
}

// sortFindings puts findings in reading order.
func sortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].File != fs[j].File {
			return fs[i].File < fs[j].File
		}
		return fs[i].Line < fs[j].Line
	})
}
