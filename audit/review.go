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
	"math"
	"slices"
	"strconv"
	"strings"
)

// Finding is one thing the review found, with its place and its fix.
type Finding struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Severity Severity `json:"severity"`
	Rule     string   `json:"rule"`
	Object   string   `json:"object"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix"`
}

// Partial reports whether some of the input could not be read. What an
// object points at may then be in the part that is missing, so the review
// does not claim that it does not exist.
func (s *Set) Partial() bool { return len(s.Errors) > 0 }

// Review checks every object by itself and against the others in the set.
func (s *Set) Review() []Finding {
	r := &reviewer{set: s}
	for _, o := range s.Objects {
		if m := templateOf(o); m != nil {
			r.workloads = append(r.workloads, m)
		}
	}
	for _, o := range s.Objects {
		r.api(o)
		r.basics(o)
		r.security(o)
		r.rbac(o)
	}
	r.duplicates()
	for _, w := range r.workloads {
		r.selector(w)
	}
	if !s.Partial() {
		for _, o := range s.Objects {
			switch o.Kind {
			case KindService:
				r.service(o)
			case KindIngress:
				r.ingress(o)
			case KindHorizontalPodAutoscaler:
				r.hpa(o)
			case KindPodDisruptionBudget:
				r.pdb(o)
			}
		}
		r.budgets()
	}
	sortFindings(r.out)
	return r.out
}

type reviewer struct {
	set       *Set
	workloads []*workload
	out       []Finding
}

func (r *reviewer) report(o *Object, sev Severity, rule, message, fix string, path ...any) {
	r.out = append(r.out, Finding{
		File: o.File, Line: o.Line(path...), Severity: sev, Rule: rule,
		Object: o.Ref(), Message: message, Fix: fix,
	})
}

// workload is an object that runs pods, with the labels its pods get.
type workload struct {
	*Object
	labels map[string]string
	spec   map[string]any
	at     []any // path to spec
}

// templateOf finds the pods an object runs. A custom resource with a pod
// template in spec.template (an Argo Rollout, for example) counts too.
func templateOf(o *Object) *workload {
	at := templatePath(o.Kind)
	if at == nil {
		if Dig(o.Body, fieldSpec, fieldTemplate, fieldSpec, fieldContainers) == nil {
			return nil
		}
		at = []any{fieldSpec, fieldTemplate}
	}
	w := &workload{Object: o, labels: Labels(Dig(o.Body, join(at, "metadata", "labels")...)), at: join(at, fieldSpec)}
	w.spec, _ = Dig(o.Body, w.at...).(map[string]any)
	return w
}

// sameNamespace treats a missing namespace as a match: it is chosen with -n
// when the manifest is applied.
func sameNamespace(a, b *Object) bool {
	return a.Namespace == b.Namespace || a.Namespace == "" || b.Namespace == ""
}

// neighbours are the workloads in an object's namespace.
func (r *reviewer) neighbours(o *Object) []*workload {
	var out []*workload
	for _, w := range r.workloads {
		if sameNamespace(o, w.Object) {
			out = append(out, w)
		}
	}
	return out
}

func (r *reviewer) basics(o *Object) {
	for _, f := range Basics(o.Kind, o.Name, o.Body) {
		sev := f.Severity
		switch f.Rule {
		case RuleSingleReplica:
			// An autoscaler sets the number, and a budget means that
			// somebody has thought about it.
			if len(r.targeting(o, KindHorizontalPodAutoscaler)) > 0 || len(r.targeting(o, KindPodDisruptionBudget)) > 0 {
				continue
			}
		case RuleMemoryLimit, RuleRequests, "no-cpu-request", "no-memory-request":
			if r.limitRange(o) {
				continue
			}
		case RuleReadiness:
			if len(r.targeting(o, KindService)) > 0 {
				sev = Medium
			}
		}
		r.report(o, sev, f.Rule, strings.TrimPrefix(f.Message, o.Ref()+" "), f.Fix, f.Path...)
	}
}

// limitRange reports a LimitRange in the set that gives containers in o's
// namespace their defaults, so that a missing value is not missing.
func (r *reviewer) limitRange(o *Object) bool {
	for _, l := range r.set.Objects {
		if l.Kind != "LimitRange" || !sameNamespace(l, o) {
			continue
		}
		for _, item := range Maps(Dig(l.Body, fieldSpec, "limits")) {
			if Str(item, "type") == "Container" && (item["default"] != nil || item["defaultRequest"] != nil) {
				return true
			}
		}
	}
	return false
}

// targeting lists the objects of a kind that select or scale o's pods.
func (r *reviewer) targeting(o *Object, kind string) []*Object {
	w := templateOf(o)
	var out []*Object
	for _, t := range r.set.Objects {
		if t.Kind != kind || !sameNamespace(t, o) {
			continue
		}
		hit := false
		switch kind {
		case KindHorizontalPodAutoscaler:
			hit = Str(t.Body, fieldSpec, "scaleTargetRef", "kind") == o.Kind && Str(t.Body, fieldSpec, "scaleTargetRef", "name") == o.Name
		case KindPodDisruptionBudget:
			hit = w != nil && Dig(t.Body, fieldSpec, "selector") != nil && matches(Dig(t.Body, fieldSpec, "selector"), w.labels)
		case KindService:
			sel := Labels(Dig(t.Body, fieldSpec, "selector"))
			hit = w != nil && len(sel) > 0 && Subset(sel, w.labels)
		}
		if hit {
			out = append(out, t)
		}
	}
	return out
}

func (r *reviewer) security(o *Object) {
	w := templateOf(o)
	if w == nil || w.spec == nil {
		return
	}
	r.hostNamespaces(w)
	r.hostPaths(w)
	if u, ok := Number(Dig(w.spec, "securityContext", "runAsUser")); ok && u == 0 {
		r.report(o, Medium, "runs-as-root", "its pods run as root (runAsUser: 0)",
			"Set runAsUser to a non-zero UID the image supports, and runAsNonRoot: true.", join(w.at, "securityContext", "runAsUser")...)
	}
	for i, c := range Maps(w.spec[fieldInitContainers]) {
		at, name := join(w.at, fieldInitContainers, i), Str(c, "name")
		if tag := FloatingTag(Str(c, "image")); tag != "" {
			r.report(o, Medium, RuleFloatingTag, fmt.Sprintf("init container %q runs %s, %s", name, Str(c, "image"), tag),
				"Pin a version tag or a digest, so that every node runs the same image and a rollback has something to go back to.", join(at, "image")...)
		}
		r.container(o, c, at, name)
	}
	for i, c := range Maps(w.spec[fieldContainers]) {
		r.container(o, c, join(w.at, fieldContainers, i), Str(c, "name"))
	}
}

func (r *reviewer) hostNamespaces(w *workload) {
	for _, f := range []struct {
		field, gives string
		severity     Severity
	}{
		{"hostNetwork", "its pods share the node's network, including everything that listens on localhost", Medium},
		{"hostPID", "its pods see and can signal every process on the node", High},
		{"hostIPC", "its pods share memory segments with the node", High},
	} {
		if truthy(w.spec[f.field]) {
			r.report(w.Object, f.severity, "host-namespace", fmt.Sprintf("%s is on: %s", f.field, f.gives),
				fmt.Sprintf("Remove %s unless this is a node agent that needs it.", f.field), join(w.at, f.field)...)
		}
	}
}

func (r *reviewer) hostPaths(w *workload) {
	for i, v := range Maps(w.spec["volumes"]) {
		if v["hostPath"] == nil {
			continue
		}
		sev, how := High, "for writing"
		if readOnlyVolume(w.spec, Str(v, "name")) {
			sev, how = Medium, "read-only"
		}
		r.report(w.Object, sev, "host-path", fmt.Sprintf("volume %q mounts %s from the node %s", Str(v, "name"), Str(v, "hostPath", "path"), how),
			"Use a PersistentVolumeClaim or an emptyDir. If this is a node agent, mount the narrowest path it needs, read-only where possible.",
			join(w.at, "volumes", i, "hostPath")...)
	}
}

func (r *reviewer) container(o *Object, c map[string]any, at []any, name string) {
	if truthy(Dig(c, "securityContext", "privileged")) {
		r.report(o, High, "privileged", fmt.Sprintf("container %q is privileged, so root inside it is root on the node", name),
			"Remove privileged: true. If it needs one kernel feature, add that one capability in securityContext.capabilities.add.",
			join(at, "securityContext", "privileged")...)
	}
	caps, _ := Dig(c, "securityContext", "capabilities", "add").([]any)
	for i, v := range caps {
		if added, _ := v.(string); added == "ALL" || strings.TrimPrefix(added, "CAP_") == "SYS_ADMIN" {
			r.report(o, High, "dangerous-capability", fmt.Sprintf("container %q adds the capability %s, which is close to being privileged", name, added),
				"Add only the capabilities it uses, and drop the rest with drop: [ALL].", join(at, "securityContext", "capabilities", "add", i)...)
		}
	}
	if u, ok := Number(Dig(c, "securityContext", "runAsUser")); ok && u == 0 {
		r.report(o, Medium, "runs-as-root", fmt.Sprintf("container %q runs as root (runAsUser: 0)", name),
			"Set runAsUser to a non-zero UID the image supports, and runAsNonRoot: true.", join(at, "securityContext", "runAsUser")...)
	}
	for i, e := range Maps(c["env"]) {
		if v := Str(e, "value"); secretName(Str(e, "name")) && v != "" && !strings.HasPrefix(v, "/") && !strings.Contains(v, "$(") {
			// The value itself is never repeated, here or anywhere else.
			r.report(o, High, RulePlaintextSecret, fmt.Sprintf("container %q has the value of %s written in the manifest", name, Str(e, "name")),
				"Move the value to a Secret and read it with valueFrom.secretKeyRef. If this file was ever shared, change the credential.", join(at, "env", i, "value")...)
		}
	}
}

// secretName tells environment variables that hold a credential by name.
func secretName(name string) bool {
	name = strings.ToUpper(name)
	for _, s := range []string{"PASSWORD", "PASSWD", "TOKEN", "SECRET", "API_KEY", "APIKEY", "SECRET_KEY", "PRIVATE_KEY", "SECRET_ACCESS_KEY"} {
		if name == s || strings.HasSuffix(name, "_"+s) {
			return true
		}
	}
	return false
}

// allContainers are the init containers and the containers of a pod.
func allContainers(spec map[string]any) []map[string]any {
	return append(Maps(spec[fieldInitContainers]), Maps(spec[fieldContainers])...)
}

// readOnlyVolume: every container that mounts the volume mounts it read-only.
func readOnlyVolume(spec map[string]any, volume string) bool {
	mounted := false
	for _, c := range allContainers(spec) {
		for _, m := range Maps(c["volumeMounts"]) {
			if Str(m, "name") != volume {
				continue
			}
			if !truthy(m["readOnly"]) {
				return false
			}
			mounted = true
		}
	}
	return mounted
}

func (r *reviewer) rbac(o *Object) {
	switch o.Kind {
	case "Role", "ClusterRole":
		for i, rule := range Maps(o.Body["rules"]) {
			if has(rule["verbs"], "*") && has(rule["resources"], "*") && has(rule["apiGroups"], "*") {
				r.report(o, High, "wildcard-rbac", "allows every verb on every resource in every API group",
					"List the API groups, resources and verbs it uses. Whoever holds this role can also read every Secret in its scope.", "rules", i)
			}
		}
	case "ClusterRoleBinding":
		if Str(o.Body, "roleRef", "name") == "cluster-admin" {
			r.report(o, High, "wildcard-rbac", "makes its subjects cluster-admin",
				"Bind a role with only the permissions they need, in a RoleBinding if one namespace is enough.", "roleRef", "name")
		}
	}
}

func (r *reviewer) duplicates() {
	type key struct{ group, kind, namespace, name string }
	first := map[key]*Object{}
	for _, o := range r.set.Objects {
		if o.Name == "" {
			continue
		}
		group, _, ok := strings.Cut(o.APIVersion, "/")
		if !ok {
			group = ""
		}
		k := key{group, o.Kind, o.Namespace, o.Name}
		if f := first[k]; f != nil {
			r.report(o, High, "duplicate-object", fmt.Sprintf("is already defined at %s:%d", f.File, f.Line("kind")),
				"Keep one of the two. When both are applied, the later one overwrites the earlier one.", "metadata", "name")
			continue
		}
		first[k] = o
	}
}

// selector: a workload that does not select its own pods is rejected.
func (r *reviewer) selector(w *workload) {
	switch w.Kind {
	case KindDeployment, KindStatefulSet, KindDaemonSet, KindReplicaSet:
	default:
		return
	}
	if sel := Dig(w.Body, fieldSpec, "selector"); sel != nil && !matches(sel, w.labels) {
		r.report(w.Object, High, "selector-mismatch", "spec.selector does not match the labels of its own pod template",
			"Make spec.selector.matchLabels a subset of spec.template.metadata.labels. The API server rejects the object otherwise.", fieldSpec, "selector")
	}
}

func (r *reviewer) service(o *Object) {
	sel := Labels(Dig(o.Body, fieldSpec, "selector"))
	near := r.neighbours(o)
	if len(sel) == 0 || len(near) == 0 || Str(o.Body, fieldSpec, "type") == "ExternalName" {
		return // selects nothing on purpose, or there is nothing here to compare with
	}
	var hit []*workload
	for _, w := range near {
		if Subset(sel, w.labels) {
			hit = append(hit, w)
		}
	}
	if len(hit) == 0 {
		r.report(o, High, "service-no-target", fmt.Sprintf("its selector (%s) matches no pods defined in these files", selectorText(sel)),
			"Make the selector match the labels in the workload's spec.template.metadata.labels. If the pods are defined elsewhere, check it there.", fieldSpec, "selector")
		return
	}
	for i, p := range Maps(Dig(o.Body, fieldSpec, "ports")) {
		name, ok := p["targetPort"].(string)
		if _, err := strconv.Atoi(name); !ok || err == nil {
			continue // a number needs no declared containerPort
		}
		if !slices.ContainsFunc(hit, func(w *workload) bool { return w.namesPort(name) }) {
			r.report(o, High, "service-port-missing", fmt.Sprintf("targetPort %q is not a named port of any pod it selects", name),
				"Name the container's port the same, or use the port number as targetPort.", fieldSpec, "ports", i, "targetPort")
		}
	}
}

// namesPort reports whether a container of the workload has a port with
// this name.
func (w *workload) namesPort(name string) bool {
	for _, c := range allContainers(w.spec) {
		for _, p := range Maps(c["ports"]) {
			if Str(p, "name") == name {
				return true
			}
		}
	}
	return false
}

func (r *reviewer) ingress(o *Object) {
	services := map[string]bool{}
	for _, s := range r.set.Objects {
		if s.Kind == KindService && sameNamespace(s, o) {
			services[s.Name] = true
		}
	}
	if len(services) == 0 {
		return
	}
	check := func(backend any, path ...any) {
		if name := Str(backend, "service", "name"); name != "" && !services[name] {
			r.report(o, Medium, "ingress-no-service", fmt.Sprintf("sends traffic to the service %q, which is not in these files", name),
				"Correct the name, or make sure that the Service exists in the same namespace.", append(path, "service", "name")...)
		}
	}
	check(Dig(o.Body, fieldSpec, "defaultBackend"), fieldSpec, "defaultBackend")
	for i, rule := range Maps(Dig(o.Body, fieldSpec, "rules")) {
		for j, p := range Maps(Dig(rule, "http", "paths")) {
			check(p["backend"], fieldSpec, "rules", i, "http", "paths", j, "backend")
		}
	}
}

func (r *reviewer) hpa(o *Object) {
	kind, name := Str(o.Body, fieldSpec, "scaleTargetRef", "kind"), Str(o.Body, fieldSpec, "scaleTargetRef", "name")
	near := r.neighbours(o)
	if name == "" || len(near) == 0 {
		return
	}
	var target *workload
	for _, w := range near {
		if w.Kind == kind && w.Name == name {
			target = w
		}
	}
	if target == nil {
		for _, t := range r.set.Objects {
			if t.Kind == kind && t.Name == name && sameNamespace(t, o) {
				return // a custom resource without a pod template of its own
			}
		}
		r.report(o, High, "hpa-no-target", fmt.Sprintf("scales %s/%s, which is not in these files", strings.ToLower(kind), name),
			"Correct spec.scaleTargetRef. If the workload is defined elsewhere, check the name there.", fieldSpec, "scaleTargetRef", "name")
		return
	}
	r.hpaRequests(o, target)
	if Dig(target.Body, fieldSpec, "replicas") != nil {
		r.report(target.Object, Medium, "hpa-fights-replicas", fmt.Sprintf("sets spec.replicas, and %s scales it too", o.Ref()),
			"Remove spec.replicas. Otherwise every apply that carries it resets the number the autoscaler has chosen.", fieldSpec, "replicas")
	}
}

// hpaRequests: CPU utilization cannot be computed without a CPU request.
func (r *reviewer) hpaRequests(o *Object, target *workload) {
	if !cpuUtilization(o) || r.limitRange(target.Object) {
		return
	}
	for i, c := range Maps(target.spec[fieldContainers]) {
		if slices.Contains(MissingRequests(target.spec, c), "cpu") {
			r.report(o, High, "hpa-no-cpu-request", fmt.Sprintf(
				"scales on CPU utilization, but container %q of %s (%s:%d) has no cpu request, and utilization is a percentage of the request",
				Str(c, "name"), target.Ref(), target.File, target.Line(join(target.at, fieldContainers, i)...)),
				"Set resources.requests.cpu on that container. Until then the autoscaler cannot compute the metric.", fieldSpec)
		}
	}
}

// cpuUtilization: the autoscaler compares CPU use with the request, which
// is also its default when it names no metric.
func cpuUtilization(o *Object) bool {
	metrics := Maps(Dig(o.Body, fieldSpec, "metrics"))
	if len(metrics) == 0 {
		return true
	}
	for _, m := range metrics {
		if Str(m, "type") == "Resource" && Str(m, "resource", "name") == "cpu" &&
			(Str(m, "resource", "target", "type") == "Utilization" || Dig(m, "resource", "targetAverageUtilization") != nil) {
			return true
		}
	}
	return false
}

func (r *reviewer) pdb(o *Object) {
	sel := Dig(o.Body, fieldSpec, "selector")
	near := r.neighbours(o)
	if sel == nil || len(near) == 0 {
		return
	}
	var hit []*workload
	for _, w := range near {
		if matches(sel, w.labels) {
			hit = append(hit, w)
		}
	}
	if len(hit) == 0 {
		r.report(o, Medium, "pdb-no-target", "its selector matches no pods defined in these files, so it protects nothing here",
			"Make the selector match the labels in the workload's spec.template.metadata.labels.", fieldSpec, "selector")
		return
	}
	var total int64
	for _, w := range hit {
		n, ok := Replicas(w.Kind, w.Body)
		for _, h := range r.targeting(w.Object, KindHorizontalPodAutoscaler) {
			n, ok = Number(Dig(h.Body, fieldSpec, "maxReplicas"))
		}
		if !ok {
			return // a DaemonSet, a bare Pod: the number is not in the files
		}
		total += n
	}
	field, allowed := "", int64(1)
	if v := Dig(o.Body, fieldSpec, "maxUnavailable"); v != nil {
		if n, ok := scaled(v, total); ok {
			field, allowed = "maxUnavailable", n
		}
	} else if v := Dig(o.Body, fieldSpec, "minAvailable"); v != nil {
		if n, ok := scaled(v, total); ok {
			field, allowed = "minAvailable", total-n
		}
	}
	if field != "" && total > 0 && allowed <= 0 {
		r.report(o, High, "pdb-blocks-drain", fmt.Sprintf("never allows an eviction: %s is %v and the pods it selects number %d at most",
			field, Dig(o.Body, fieldSpec, field), total),
			"Use maxUnavailable: 1, or run more replicas than minAvailable. Until then kubectl drain cannot finish on a node with one of these pods.", fieldSpec, field)
	}
}

// scaled reads a number or a percentage of total, rounded up as the
// disruption controller does.
func scaled(v any, total int64) (int64, bool) {
	if s, ok := v.(string); ok {
		p, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || !strings.HasSuffix(s, "%") {
			return 0, false
		}
		return int64(math.Ceil(p * float64(total) / 100)), true
	}
	return Number(v)
}

// budgets: several replicas that may all be evicted at once.
func (r *reviewer) budgets() {
	for _, w := range r.workloads {
		n, ok := Replicas(w.Kind, w.Body)
		if !ok || n < 2 || len(r.targeting(w.Object, KindPodDisruptionBudget)) > 0 {
			continue
		}
		r.report(w.Object, Low, "no-disruption-budget", fmt.Sprintf("runs %d replicas, and no PodDisruptionBudget in these files covers them", n),
			"Add a PodDisruptionBudget with maxUnavailable: 1, so that draining several nodes does not evict all of them at once.", fieldSpec, "replicas")
	}
}

// matches evaluates a LabelSelector. An empty one matches everything.
func matches(selector any, l map[string]string) bool {
	if !Subset(Labels(Dig(selector, "matchLabels")), l) {
		return false
	}
	for _, e := range Maps(Dig(selector, "matchExpressions")) {
		value, exists := l[Str(e, "key")]
		in := exists && has(e["values"], value)
		switch Str(e, "operator") {
		case "In":
			if !in {
				return false
			}
		case "NotIn":
			if in {
				return false
			}
		case "Exists":
			if !exists {
				return false
			}
		case "DoesNotExist":
			if exists {
				return false
			}
		}
	}
	return true
}

// Subset reports whether l has every label of sel, as a Service selects pods.
func Subset(sel, l map[string]string) bool {
	for k, v := range sel {
		if got, ok := l[k]; !ok || got != v {
			return false
		}
	}
	return true
}

// Labels reads a map of labels.
func Labels(v any) map[string]string {
	m, _ := v.(map[string]any)
	out := map[string]string{}
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func selectorText(sel map[string]string) string {
	var parts []string
	for _, k := range sortedKeys(sel) {
		parts = append(parts, k+"="+sel[k])
	}
	return strings.Join(parts, ",")
}

func has(list any, want string) bool {
	l, _ := list.([]any)
	for _, v := range l {
		if s, _ := v.(string); s == want {
			return true
		}
	}
	return false
}

// truthy accepts the YAML 1.1 spellings kubectl reads as true.
func truthy(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		switch strings.ToLower(b) {
		case "yes", "on", "y", "true":
			return true
		}
	}
	return false
}
