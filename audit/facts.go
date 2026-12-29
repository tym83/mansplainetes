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

// Package audit states checkable facts about Kubernetes manifests: what an
// object sets, what it leaves out, and what it points at. It holds no
// opinions. The admission webhook and "mansplainctl review" both read their
// facts from here, so he says the same true things on both sides.
package audit

import (
	"fmt"
	"strconv"
	"strings"
)

// Severity says how much a finding matters.
type Severity string

// The severities, from the most to the least serious.
const (
	High   Severity = "high"
	Medium Severity = "medium"
	Low    Severity = "low"
)

// Rank orders severities; an unknown one ranks 0.
func (s Severity) Rank() int {
	switch s {
	case High:
		return 3
	case Medium:
		return 2
	case Low:
		return 1
	}
	return 0
}

// RulePlaintextSecret is a credential written in a manifest.
const RulePlaintextSecret = "plaintext-secret"

// The rules both the webhook and the review use.
const (
	RuleSingleReplica = "single-replica"
	RuleFloatingTag   = "floating-tag"
	RuleMemoryLimit   = "no-memory-limit"
	RuleRequests      = "no-requests"
	RuleReadiness     = "no-readiness-probe"
	RuleLiveness      = "no-liveness-probe"
)

// Fact is one thing an object shows about itself.
type Fact struct {
	Rule      string
	Severity  Severity
	Container string // the container it is about, if any
	Message   string // what is the case, without a final period
	Fix       string // what to do about it, as full sentences
	Path      []any  // where in the object: map keys and list indexes
}

// Basics are the facts about an object's pods that the webhook comments on
// too: replicas, image tags, limits, requests and probes.
func Basics(kind, name string, obj map[string]any) []Fact {
	spec, at := PodSpec(kind, obj)
	if spec == nil {
		return nil
	}
	var out []Fact
	if n, ok := Replicas(kind, obj); ok && n == 1 {
		out = append(out, Fact{
			Rule: RuleSingleReplica, Severity: Low, Path: []any{fieldSpec, "replicas"},
			Message: fmt.Sprintf("%s/%s runs a single replica", strings.ToLower(kind), name),
			Fix: "If it has to survive a node drain, run at least 2 replicas and add a PodDisruptionBudget. " +
				"If the application cannot run as several copies, leave it at 1.",
		})
	}
	longRunning := kind != KindJob && kind != KindCronJob
	for i, c := range Maps(spec[fieldContainers]) {
		cname := Str(c, "name")
		add := func(rule string, sev Severity, message, fix string, path ...any) {
			out = append(out, Fact{
				Rule: rule, Severity: sev, Container: cname, Message: message, Fix: fix,
				Path: append(join(at, fieldContainers, i), path...),
			})
		}
		if tag := FloatingTag(Str(c, "image")); tag != "" {
			add(RuleFloatingTag, Medium, fmt.Sprintf("container %q runs %s, %s", cname, Str(c, "image"), tag),
				"Pin a version tag or a digest, so that every node runs the same image and a rollback has something to go back to.", "image")
		}
		if Dig(c, "resources", "limits", "memory") == nil && Dig(spec, "resources", "limits", "memory") == nil {
			add(RuleMemoryLimit, Medium, fmt.Sprintf("container %q has no memory limit", cname),
				"Set resources.limits.memory, so that a leak gets this container restarted instead of starving its node.", "resources")
		}
		switch missing := MissingRequests(spec, c); len(missing) {
		case 2:
			add(RuleRequests, Medium, fmt.Sprintf("container %q has no resource requests", cname),
				"Set resources.requests.cpu and resources.requests.memory to what it normally uses. The scheduler places pods by their requests.", "resources")
		case 1:
			add("no-"+missing[0]+"-request", Medium, fmt.Sprintf("container %q has no %s request", cname, missing[0]),
				fmt.Sprintf("Set resources.requests.%s to what it normally uses. The scheduler places pods by their requests.", missing[0]), "resources")
		}
		if longRunning && c["readinessProbe"] == nil {
			add(RuleReadiness, Low, fmt.Sprintf("container %q has no readiness probe", cname),
				"Add a readinessProbe if anything sends it traffic. Without one it counts as ready as soon as it has started.")
		}
		if longRunning && c["livenessProbe"] == nil {
			add(RuleLiveness, Low, fmt.Sprintf("container %q has no liveness probe", cname),
				"Add a livenessProbe if the process can hang without exiting. If it always exits when it breaks, it does not need one.")
		}
	}
	return out
}

// MissingRequests lists which of cpu and memory a container does not
// request. A limit counts as a request, because the API server copies it
// into one, and so do requests and limits set for the pod as a whole.
func MissingRequests(podSpec, container map[string]any) []string {
	var out []string
	for _, r := range []string{"cpu", "memory"} {
		found := false
		for _, m := range []map[string]any{container, podSpec} {
			found = found || Dig(m, "resources", "requests", r) != nil || Dig(m, "resources", "limits", r) != nil
		}
		if !found {
			out = append(out, r)
		}
	}
	return out
}

// Replicas is how many replicas a Deployment, StatefulSet, ReplicaSet or
// ReplicationController asks for; the API server's default is 1. Only a
// Deployment or a StatefulSet is worth a comment, so ok is false for
// everything else.
func Replicas(kind string, obj map[string]any) (n int64, ok bool) {
	if kind != KindDeployment && kind != KindStatefulSet {
		return 0, false
	}
	v := Dig(obj, fieldSpec, "replicas")
	if v == nil {
		return 1, true
	}
	return Number(v)
}

// FloatingTag describes an image reference that does not pin a version:
// no tag at all or ":latest", and no digest. It returns "" otherwise.
func FloatingTag(image string) string {
	if image == "" || strings.Contains(image, "@") {
		return ""
	}
	last := image[strings.LastIndex(image, "/")+1:]
	_, tag, hasTag := strings.Cut(last, ":")
	switch {
	case !hasTag:
		return "with no tag, which means latest"
	case tag == "latest":
		return "the latest tag"
	}
	return ""
}

// PodSpec is the pod spec of a Pod or of a workload's pod template, and the
// path to it.
func PodSpec(kind string, obj map[string]any) (map[string]any, []any) {
	at := templatePath(kind)
	if at == nil {
		return nil, nil
	}
	at = join(at, fieldSpec)
	m, _ := Dig(obj, at...).(map[string]any)
	return m, at
}

// templatePath is the path to what holds the pod's metadata and spec: the
// object itself for a Pod (an empty path), the template for a workload. It
// is nil for a kind that runs no pods.
func templatePath(kind string) []any {
	switch kind {
	case KindPod:
		return []any{}
	case KindCronJob:
		return []any{fieldSpec, "jobTemplate", fieldSpec, fieldTemplate}
	case KindDeployment, KindStatefulSet, KindDaemonSet, KindReplicaSet, KindJob, "ReplicationController":
		return []any{fieldSpec, fieldTemplate}
	}
	return nil
}

// join appends to a copy of path, so that paths never share memory.
func join(path []any, more ...any) []any {
	return append(append(make([]any, 0, len(path)+len(more)), path...), more...)
}

// Dig follows map keys (string) and list indexes (int) into a value.
func Dig(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[k]
		case int:
			l, ok := v.([]any)
			if !ok || k < 0 || k >= len(l) {
				return nil
			}
			v = l[k]
		default:
			return nil
		}
	}
	return v
}

// Str is Dig for a string; anything else is "".
func Str(v any, path ...any) string {
	s, _ := Dig(v, path...).(string)
	return s
}

// Maps returns a list's items as maps. An item that is not a map stays in
// place as nil, so that indexes keep their meaning.
func Maps(v any) []map[string]any {
	l, _ := v.([]any)
	out := make([]map[string]any, len(l))
	for i := range l {
		out[i], _ = l[i].(map[string]any)
	}
	return out
}

// Number reads a JSON number, or a number written as a string.
func Number(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case string:
		i, err := strconv.ParseInt(n, 10, 64)
		return i, err == nil
	}
	return 0, false
}
