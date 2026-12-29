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
	"slices"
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
		for n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		next, at := child(n, p)
		if next == nil {
			return line
		}
		n, line = next, at
	}
	return line
}

// child is what a map key or a list index leads to, and its line.
func child(n *yaml.Node, step any) (*yaml.Node, int) {
	switch k := step.(type) {
	case string:
		if n.Kind != yaml.MappingNode {
			return nil, 0
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == k {
				return n.Content[i+1], n.Content[i].Line
			}
		}
	case int:
		if n.Kind == yaml.SequenceNode && k >= 0 && k < len(n.Content) {
			return n.Content[k], n.Content[k].Line
		}
	}
	return nil, 0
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

// Loader reads manifests. As with kubectl, a directory is read without its
// subdirectories unless Recursive is set.
type Loader struct {
	Recursive bool
	Stdin     io.Reader // what "-" stands for
}

// Load reads files, directories and "-". A path that cannot be read is an error in the returned Set, so one
// bad file does not hide what is wrong with the others.
func (l Loader) Load(paths ...string) *Set {
	s := &Set{}
	for _, p := range paths {
		if p == "-" {
			b, err := io.ReadAll(l.Stdin)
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
		for _, f := range l.manifests(p, s) {
			b, err := os.ReadFile(f)
			s.add(f, b, err)
		}
	}
	return s
}

// manifests lists the manifest files in a directory. What cannot be listed
// becomes an error in s.
func (l Loader) manifests(dir string, s *Set) []string {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			s.add(p, nil, err)
		case d.IsDir() && p != dir && !l.Recursive:
			return filepath.SkipDir
		case !d.IsDir() && manifestExt[filepath.Ext(p)]:
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		s.add(dir, nil, err)
	}
	return files
}

// add parses one file into the set.
func (s *Set) add(file string, b []byte, err error) {
	s.Files++
	if err != nil {
		if pe, ok := errors.AsType[*fs.PathError](err); ok {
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
		s.Errors = append(s.Errors, Problem{File: file, Line: n.Line, Message: err.Error()})
		return
	}
	o := &Object{
		File: file, Body: body, node: n,
		APIVersion: Str(body, "apiVersion"), Kind: Str(body, "kind"),
		Name: Str(body, "metadata", "name"), Namespace: Str(body, "metadata", "namespace"),
	}
	switch {
	case o.APIVersion == "" || o.Kind == "":
		s.Skipped = append(s.Skipped, Problem{File: file, Line: n.Line, Message: "no apiVersion and kind, so not a Kubernetes object"})
	case strings.HasPrefix(o.APIVersion, "kustomize.config.k8s.io/"):
		s.Skipped = append(s.Skipped, Problem{
			File: file, Line: n.Line,
			Message: "a kustomization; to review what it builds, run: kubectl kustomize <dir> | mansplainctl review -f -",
		})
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
	return slices.ContainsFunc(n.Content, commented)
}

// decode turns a YAML node into what the API server would see as JSON, with
// aliases and merge keys resolved.
func decode(n *yaml.Node) (map[string]any, error) {
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, errors.New(oneLine(err))
	}
	if _, ok := v.(map[string]any); !ok {
		return nil, errors.New("not a mapping")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("cannot be written as JSON: %w", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("cannot be read back as JSON: %w", err)
	}
	return out, nil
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
