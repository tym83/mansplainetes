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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// found lists findings as "file:line rule", which is what a reader acts on.
func found(s *Set) []string {
	var out []string
	for _, f := range s.Review() {
		out = append(out, fmt.Sprintf("%s:%d %s", filepath.Base(f.File), f.Line, f.Rule))
	}
	return out
}

// parse reads one manifest from a string.
func parse(t *testing.T, manifest string) *Set {
	t.Helper()
	s := Load([]string{"-"}, false, strings.NewReader(manifest))
	if len(s.Errors) > 0 {
		t.Fatalf("%v", s.Errors)
	}
	return s
}

func rules(t *testing.T, manifest string) string {
	t.Helper()
	var out []string
	for _, f := range parse(t, manifest).Review() {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

func TestShopFindingsPointAtTheRightLines(t *testing.T) {
	s := Load([]string{"testdata/shop"}, false, nil)
	got := strings.Join(found(s), "\n")
	want := strings.Join([]string{
		"scaling.yaml:1 removed-api",
		"scaling.yaml:5 hpa-no-cpu-request",
		"scaling.yaml:20 hpa-no-target",
		"web.yaml:8 hpa-fights-replicas",
		"web.yaml:18 no-memory-limit",
		"web.yaml:18 no-requests",
		"web.yaml:18 no-readiness-probe",
		"web.yaml:18 no-liveness-probe",
		"web.yaml:19 floating-tag",
		"web.yaml:25 plaintext-secret",
		"web.yaml:26 no-readiness-probe",
		"web.yaml:26 no-liveness-probe",
		"web.yaml:29 privileged",
		"web.yaml:39 host-path",
		"web.yaml:47 service-no-target",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, f := range s.Review() {
		if strings.Contains(f.Message+f.Fix, "hunter2") {
			t.Errorf("the value of a secret is repeated: %+v", f)
		}
		if f.Fix == "" || f.Severity.Rank() == 0 || strings.HasSuffix(f.Message, ".") {
			t.Errorf("incomplete finding: %+v", f)
		}
	}
}

func TestTidyIsClean(t *testing.T) {
	if got := found(Load([]string{"testdata/tidy"}, false, nil)); len(got) != 0 {
		t.Errorf("found fault with a tidy manifest: %v", got)
	}
}

const pod = `
      containers:
      - name: a
        image: a:1
        resources: {requests: {cpu: 1, memory: 1Gi}, limits: {memory: 1Gi}}
        readinessProbe: {tcpSocket: {port: 1}}
        livenessProbe: {tcpSocket: {port: 1}}
`

func deployment(name string, replicas string, extra string) string {
	return fmt.Sprintf(`
apiVersion: apps/v1
kind: Deployment
metadata: {name: %s}
spec:
  replicas: %s
  selector: {matchLabels: {app: %s}}
  template:
    metadata: {labels: {app: %s, tier: front}}
    spec:%s%s
---`, name, replicas, name, name, pod, extra)
}

func TestReferencesInsideTheSet(t *testing.T) {
	web := deployment("web", "2", "")
	pdb := func(spec string) string {
		return "\napiVersion: policy/v1\nkind: PodDisruptionBudget\nmetadata: {name: b}\nspec: {" + spec + "}\n"
	}
	match := "selector: {matchLabels: {app: web}}"
	service := func(spec string) string {
		return "\napiVersion: v1\nkind: Service\nmetadata: {name: s}\nspec: {" + spec + "}\n---" + pdb("maxUnavailable: 1, "+match)
	}
	for name, tc := range map[string]struct{ manifest, want string }{
		"no budget":                {web, "no-disruption-budget"},
		"budget":                   {web + pdb("maxUnavailable: 1, "+match), ""},
		"budget by expression":     {web + pdb("maxUnavailable: 1, selector: {matchExpressions: [{key: tier, operator: In, values: [front]}]}"), ""},
		"budget equal to replicas": {web + pdb("minAvailable: 2, "+match), "pdb-blocks-drain"},
		"budget of 100%":           {web + pdb("minAvailable: 100%, "+match), "pdb-blocks-drain"},
		"budget rounds up":         {web + pdb("minAvailable: 51%, "+match), "pdb-blocks-drain"},
		"half is fine":             {web + pdb("minAvailable: 50%, "+match), ""},
		"budget of nothing":        {web + pdb("maxUnavailable: 0, "+match), "pdb-blocks-drain"},
		"budget for nobody":        {web + pdb("maxUnavailable: 1, selector: {matchLabels: {app: x}}"), "no-disruption-budget pdb-no-target"},
		"service":                  {web + service("selector: {app: web}, ports: [{port: 80}]"), ""},
		"service by number":        {web + service("selector: {app: web}, ports: [{port: 80, targetPort: 8080}]"), ""},
		"service to a named port":  {web + service("selector: {app: web}, ports: [{port: 80, targetPort: http}]"), "service-port-missing"},
		"service without selector": {web + service("ports: [{port: 80}]"), ""},
		"lonely service":           {"apiVersion: v1\nkind: Service\nmetadata: {name: s}\nspec: {selector: {app: x}}", ""},
		"other namespace": {strings.Replace(web, "{name: web}", "{name: web, namespace: a}", 1) +
			strings.Replace(service("selector: {app: other}"), "{name: s}", "{name: s, namespace: b}", 1), ""},
		"single replica": {deployment("web", "1", ""), "single-replica"},
		"single replica, somebody thought about it": {deployment("web", "1", "") + pdb("maxUnavailable: 1, "+match), ""},
		"duplicate": {web + web + pdb("maxUnavailable: 1, "+match), "duplicate-object"},
		"ingress": {web + service("selector: {app: web}") + `---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: {name: i}
spec:
  defaultBackend: {service: {name: s, port: {number: 80}}}
  rules: [{http: {paths: [{path: /, pathType: Prefix, backend: {service: {name: nope, port: {number: 80}}}}]}}]
`, "ingress-no-service"},
		"wrong own selector": {strings.Replace(web, "matchLabels: {app: web}", "matchLabels: {app: wbe}", 1) + pdb("maxUnavailable: 1, "+match), "selector-mismatch"},
	} {
		if got := rules(t, tc.manifest); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestSecurity(t *testing.T) {
	budget := "\napiVersion: policy/v1\nkind: PodDisruptionBudget\nmetadata: {name: b}\nspec: {maxUnavailable: 1, selector: {}}"
	for name, tc := range map[string]struct{ extra, want string }{
		"host namespaces": {"      hostNetwork: true\n      hostPID: true\n", "host-namespace host-namespace"},
		"yaml 1.1 yes":    {"      hostNetwork: yes\n", "host-namespace"},
		"root":            {"      securityContext: {runAsUser: 0}\n", "runs-as-root"},
		"init container":  {"      initContainers: [{name: i, image: busybox, securityContext: {capabilities: {add: [NET_ADMIN, SYS_ADMIN]}}}]\n", "floating-tag dangerous-capability"},
		"env from secret": {"      initContainers: [{name: i, image: b:1, env: [{name: TOKEN, valueFrom: {}}, {name: TOKEN, value: $(X)}, {name: TOKEN_PATH, value: x}, {name: TOKEN, value: /run/t}]}]\n", ""},
	} {
		if got := rules(t, deployment("web", "2", tc.extra)+budget); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
	if got := rules(t, "apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata: {name: r}\nrules: [{apiGroups: ['*'], resources: ['*'], verbs: ['*']}]"); got != "wildcard-rbac" {
		t.Errorf("wildcard role: %q", got)
	}
}

// Defaults that the cluster fills in from the same files are not missing.
func TestDefaultsAreNotMissing(t *testing.T) {
	bare := "apiVersion: batch/v1\nkind: Job\nmetadata: {name: j}\nspec: {template: {spec: {containers: [{name: a, image: a:1%s}]%s}}}\n"
	for name, tc := range map[string]struct{ manifest, want string }{
		"nothing set":     {fmt.Sprintf(bare, "", ""), "no-memory-limit no-requests"},
		"limits only":     {fmt.Sprintf(bare, ", resources: {limits: {cpu: 1, memory: 1Gi}}", ""), ""},
		"memory only":     {fmt.Sprintf(bare, ", resources: {limits: {memory: 1Gi}}", ""), "no-cpu-request"},
		"set for the pod": {fmt.Sprintf(bare, "", ", resources: {limits: {cpu: 1, memory: 1Gi}}"), ""},
		"limit range": {fmt.Sprintf(bare, "", "") + "---\napiVersion: v1\nkind: LimitRange\nmetadata: {name: l}\n" +
			"spec: {limits: [{type: Container, default: {memory: 1Gi}, defaultRequest: {cpu: 1}}]}", ""},
	} {
		if got := rules(t, tc.manifest); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.yaml", "---\n# nothing\n---\napiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: Endpoints\n  metadata: {name: e}\n")
	write("b.json", "{\n\t\"apiVersion\": \"v1\",\n\t\"kind\": \"ConfigMap\",\n\t\"metadata\": {\"name\": \"c\"}\n}\n")
	write("values.yaml", "replicas: 1\n")
	write("notes.txt", "{{ not yaml")
	write("sub/c.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: d}\n")
	flat := Load([]string{dir}, false, nil)
	if len(flat.Objects) != 2 || len(flat.Skipped) != 1 || len(flat.Errors) != 0 || !flat.Commented {
		t.Errorf("flat: %d objects, skipped %v, errors %v", len(flat.Objects), flat.Skipped, flat.Errors)
	}
	if got := found(flat); len(got) != 1 || got[0] != "a.yaml:8 deprecated-api" {
		t.Errorf("a List hides its items: %v", got)
	}
	if deep := Load([]string{dir}, true, nil); len(deep.Objects) != 3 {
		t.Errorf("recursive: %d objects", len(deep.Objects))
	}

	write("broken/web.yaml", deployment("web", "2", "")+"\napiVersion: v1\nkind: Service\nmetadata: {name: s}\nspec: {selector: {app: x}}\n")
	write("broken/tpl.yaml", "kind: {{ .Values.kind }}\n  a: b\n")
	broken := Load([]string{filepath.Join(dir, "broken"), filepath.Join(dir, "missing.yaml")}, false, nil)
	if len(broken.Errors) != 2 || !strings.Contains(broken.Errors[0].Message, "helm template") {
		t.Errorf("errors: %+v", broken.Errors)
	}
	if got := found(broken); len(got) != 0 {
		t.Errorf("claims about references with a file missing: %v", got)
	}
}

// Two documents without a separator between them are one broken document.
func TestMissingSeparator(t *testing.T) {
	s := Load([]string{"-"}, false, strings.NewReader("apiVersion: v1\nkind: ConfigMap\napiVersion: v1\nkind: Service\n"))
	if len(s.Errors) != 1 || !strings.Contains(s.Errors[0].Message, `"kind" already defined`) || strings.Contains(s.Errors[0].Message, "\n") {
		t.Errorf("errors: %+v", s.Errors)
	}
}

func TestAnchorsAndMergeKeys(t *testing.T) {
	got := rules(t, `
apiVersion: v1
kind: Pod
metadata: {name: p}
x: &c
  image: a:1
  resources: {limits: {cpu: 1, memory: 1Gi}}
  readinessProbe: {}
  livenessProbe: {}
spec:
  containers:
  - <<: *c
    name: a
  - <<: *c
    name: b
    image: a
`)
	if got != "floating-tag" {
		t.Errorf("got %q", got)
	}
}
