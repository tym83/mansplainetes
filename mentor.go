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

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tym83/mansplainetes/audit"
	"github.com/tym83/mansplainetes/persona"
)

const mentorUsage = `Usage: mansplainctl mentor TYPE/NAME [-n NAMESPACE] [connection flags]

He explains an object of yours to you. The facts on stdout are read from the
cluster with "kubectl get" and nothing else; the lesson around them is his,
and appears only at a terminal. Values of Secrets are never shown.

Connection flags are kubectl's: --context, --kubeconfig, --as and so on.
`

// Names that kubectl gives itself and its verbs.
const (
	kubectlName = "kubectl"
	verbApply   = "apply"
	verbGet     = "get"
	verbScale   = "scale"
)

// connectionFlags choose where and as whom kubectl reads. They are the only
// flags mentor passes on; everything else would change what "get" returns.
var connectionFlags = map[string]bool{}

func init() {
	for f := range strings.FieldsSeq(`-n --namespace --context --kubeconfig --cluster --user -s --server
		--token --as --as-group --as-uid --request-timeout --certificate-authority --client-certificate
		--client-key --tls-server-name --cache-dir`) {
		connectionFlags[f] = true
	}
}

// mentorArgs splits the command line into the object and the flags kubectl
// needs to reach it. Both TYPE/NAME and TYPE NAME work, as in kubectl.
func mentorArgs(args []string) (ref string, flags []string, err error) {
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, hasValue := strings.Cut(a, "=")
		switch {
		case !strings.HasPrefix(a, "-"):
			words = append(words, a)
		case a == "--insecure-skip-tls-verify" || connectionFlags[name] && hasValue:
			flags = append(flags, a)
		case connectionFlags[a]:
			if i++; i == len(args) {
				return "", nil, fmt.Errorf("flag needs a value: %s", a)
			}
			flags = append(flags, a, args[i])
		case strings.HasPrefix(a, "-n"):
			flags = append(flags, a)
		default:
			return "", nil, fmt.Errorf("unknown flag: %s", a)
		}
	}
	if len(words) == 2 && !strings.Contains(words[0]+words[1], "/") {
		words = []string{words[0] + "/" + words[1]}
	}
	if len(words) == 1 {
		kind, name, _ := strings.Cut(words[0], "/")
		if kind != "" && name != "" && !strings.ContainsAny(name, "/,") && !strings.Contains(kind, ",") {
			return words[0], flags, nil
		}
	}
	return "", nil, errors.New("name one object, for example deployment/web")
}

// mentor explains an object to the person who made it.
func (s *session) mentor(args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			s.print("%s", mentorUsage)
			return 0
		}
	}
	ref, flags, err := mentorArgs(args)
	if err != nil {
		return s.fail("mentor: %v", err)
	}
	s.introduce()
	s.farewell()
	obj, stderr, code := s.get(append([]string{ref, "--show-managed-fields"}, flags...), os.Stderr)
	if code != 0 {
		if code < 128 {
			s.say(s.expert.AfterFailure(stderr))
		}
		return code
	}
	l := &lesson{obj: obj, now: s.expert.now()}
	l.changes, l.yours = s.expert.changes(obj)
	l.look(func(args ...string) map[string]any {
		all := append([]string(nil), flags...)
		if ns := audit.Str(obj, "metadata", "namespace"); ns != "" {
			all = append(all, "--namespace", ns)
		}
		found, _, code := s.get(append(all, args...), nil)
		if code != 0 {
			return nil
		}
		return found
	})

	kind := audit.Str(obj, "kind")
	text, ok := kindLessons[kind]
	if !ok {
		text = fmt.Sprintf(kindLesson, kind)
	}
	intro := mentorOther
	if l.yours != nil {
		intro = mentorOwn
	}
	s.say([]string{s.expert.pick(intro), joinOpener(s.expert.pick(persona.Openers), text)})
	facts := l.facts()
	for i, f := range facts {
		if i == len(facts)-1 && l.yours != nil {
			s.say([]string{mentorOwnLine})
		}
		s.print("%-14s %s\n", f.label, f.text)
	}
	s.say([]string{s.expert.pick(mentorOutro)})
	return 0
}

// get runs "kubectl get ... -o json", the only thing mentor ever asks of a
// cluster. kubectl's own errors go to stderr when there is one.
func (s *session) get(args []string, stderr io.Writer) (map[string]any, string, int) {
	cmd := command(s.kubectl, s.depth, append([]string{verbGet, "-o", outputJSON}, args...)...)
	var out bytes.Buffer
	var tail tailBuffer
	cmd.Stdout, cmd.Stderr = &out, &tail
	if stderr != nil {
		cmd.Stderr = io.MultiWriter(stderr, &tail)
	}
	err := runForwardingSignals(cmd)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return nil, tail.String(), 128 + int(ws.Signal())
		}
		return nil, tail.String(), exit.ExitCode()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	var obj map[string]any
	if err == nil {
		if err = json.Unmarshal(out.Bytes(), &obj); err != nil {
			err = fmt.Errorf("kubectl did not return an object: %w", err)
		}
	}
	if err != nil {
		if stderr != nil {
			_, _ = fmt.Fprintln(stderr, err)
		}
		return nil, err.Error(), 1
	}
	return obj, tail.String(), 0
}

// change is one writer in an object's managedFields.
type change struct {
	manager string
	at      time.Time
	fields  []string
	verb    string // the kubectl verb behind it, if the manager is kubectl
}

// changes reads who wrote to an object, newest first, leaving out status.
// managedFields name the tool and not the person, so yours is a conclusion:
// the newest change made with a kubectl verb that he has seen you run
// successfully on that same day.
func (e *Expert) changes(obj map[string]any) (all []change, yours *change) {
	for _, m := range audit.Maps(audit.Dig(obj, "metadata", "managedFields")) {
		sub := audit.Str(m, "subresource")
		if sub == "status" {
			continue
		}
		c := change{manager: audit.Str(m, "manager"), fields: owned(m["fieldsV1"])}
		c.at, _ = time.Parse(time.RFC3339, audit.Str(m, "time"))
		switch verb, isVerb := strings.CutPrefix(c.manager, "kubectl-"); {
		case c.manager == "kubectl-client-side-apply" || c.manager == "kubectl-last-applied":
			c.verb = verbApply
		case isVerb && kubectlVerbs[verb]:
			c.verb = verb
		case c.manager == kubectlName && sub == verbScale:
			c.verb = verbScale
		case c.manager == kubectlName && audit.Str(m, "operation") == "Apply":
			c.verb = verbApply
		}
		all = append(all, c)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].at.After(all[j].at) })
	days := readState[counters](e.Counters).Days
	for i, c := range all {
		if c.verb != "" && days[c.at.Local().Format(time.DateOnly)][c.verb].OK > 0 {
			return all, &all[i]
		}
	}
	return all, nil
}

// owned lists the fields in a fieldsV1 set, two levels deep.
func owned(fields any) []string {
	var out []string
	top, _ := fields.(map[string]any)
	for k, v := range top {
		k = strings.TrimPrefix(k, "f:")
		sub, _ := v.(map[string]any)
		deeper := false
		for s := range sub {
			if name, ok := strings.CutPrefix(s, "f:"); ok {
				out = append(out, k+"."+name)
				deeper = true
			}
		}
		if !deeper {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

type fact struct{ label, text string }

// lesson is what is known about one object.
type lesson struct {
	obj      map[string]any
	now      time.Time
	changes  []change
	yours    *change
	owners   []string // controllers above it, nearest first
	services []string // services that send it traffic
	pods     []map[string]any
	sliced   bool // the endpoints of a Service could be read
	ready    int  // how many of them are ready
}

// look reads what stands around the object. Anything that cannot be read is
// left out of the lesson.
func (l *lesson) look(get func(args ...string) map[string]any) {
	l.lookUp(get)
	kind := audit.Str(l.obj, "kind")
	switch kind {
	case audit.KindPod, audit.KindDeployment, audit.KindStatefulSet, audit.KindDaemonSet, audit.KindReplicaSet:
		labels := audit.Labels(audit.Dig(l.obj, "metadata", "labels"))
		if kind != audit.KindPod {
			labels = audit.Labels(audit.Dig(l.obj, "spec", "template", "metadata", "labels"))
		}
		for _, svc := range audit.Maps(get("services")["items"]) {
			if sel := audit.Labels(audit.Dig(svc, "spec", "selector")); len(sel) > 0 && audit.Subset(sel, labels) {
				l.services = append(l.services, "service/"+audit.Str(svc, "metadata", "name"))
			}
		}
	case audit.KindService:
		l.lookAtEndpoints(get)
	}
	switch kind {
	case audit.KindPod:
		l.pods = []map[string]any{l.obj}
	case audit.KindDeployment, audit.KindStatefulSet, audit.KindDaemonSet, audit.KindReplicaSet, audit.KindJob:
		if sel := selectorQuery(audit.Dig(l.obj, "spec", "selector")); sel != "" {
			l.pods = audit.Maps(get("pods", "-l", sel)["items"])
		}
	}
}

// lookUp follows controller references from a pod to its Deployment.
func (l *lesson) lookUp(get func(args ...string) map[string]any) {
	for up := l.obj; up != nil && len(l.owners) < 3; {
		var owner map[string]any
		for _, o := range audit.Maps(audit.Dig(up, "metadata", "ownerReferences")) {
			if c, _ := o["controller"].(bool); c {
				owner = o
			}
		}
		if owner == nil {
			return
		}
		resource, name := strings.ToLower(audit.Str(owner, "kind")), audit.Str(owner, "name")
		l.owners = append(l.owners, resource+"/"+name)
		if group, version, ok := strings.Cut(audit.Str(owner, "apiVersion"), "/"); ok {
			resource += "." + version + "." + group
		}
		up = get(resource + "/" + name)
	}
}

func (l *lesson) lookAtEndpoints(get func(args ...string) map[string]any) {
	if audit.Str(l.obj, "spec", "type") == "ExternalName" {
		return
	}
	slices := get("endpointslices.discovery.k8s.io", "-l", "kubernetes.io/service-name="+audit.Str(l.obj, "metadata", "name"))
	l.sliced = slices != nil
	seen := map[string]bool{}
	for _, slice := range audit.Maps(slices["items"]) {
		for _, ep := range audit.Maps(slice["endpoints"]) {
			ready, isSet := audit.Dig(ep, "conditions", "ready").(bool)
			id := audit.Str(ep, "targetRef", "uid")
			if id == "" {
				id = fmt.Sprint(ep["addresses"])
			}
			if (ready || !isSet) && !seen[id] { // a dual-stack pod is in two slices
				seen[id] = true
				l.ready++
			}
		}
	}
}

// selectorQuery writes a LabelSelector the way kubectl -l takes it.
func selectorQuery(selector any) string {
	var out []string
	for k, v := range audit.Labels(audit.Dig(selector, "matchLabels")) {
		out = append(out, k+"="+v)
	}
	for _, e := range audit.Maps(audit.Dig(selector, "matchExpressions")) {
		var values []string
		list, _ := e["values"].([]any)
		for _, v := range list {
			values = append(values, fmt.Sprint(v))
		}
		key, in := audit.Str(e, "key"), "("+strings.Join(values, ",")+")"
		switch audit.Str(e, "operator") {
		case "In":
			out = append(out, key+" in "+in)
		case "NotIn":
			out = append(out, key+" notin "+in)
		case "Exists":
			out = append(out, key)
		case "DoesNotExist":
			out = append(out, "!"+key)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// facts is the lesson without the teacher. The last one is always about who
// changed the object.
func (l *lesson) facts() []fact {
	kind := audit.Str(l.obj, "kind")
	what := strings.ToLower(kind) + "/" + audit.Str(l.obj, "metadata", "name")
	if ns := audit.Str(l.obj, "metadata", "namespace"); ns != "" {
		what += " in " + ns
	}
	if at, err := time.Parse(time.RFC3339, audit.Str(l.obj, "metadata", "creationTimestamp")); err == nil {
		what += ", created " + ago(l.now.Sub(at))
	}
	if audit.Dig(l.obj, "metadata", "deletionTimestamp") != nil {
		what += ", being deleted"
	}
	out := []fact{{"What it is:", what}}
	add := func(label string, lines ...string) {
		for _, line := range lines {
			out = append(out, fact{label, line})
			label = ""
		}
	}
	purpose := "What it runs:"
	if spec, _ := audit.PodSpec(kind, l.obj); spec == nil {
		purpose = "What it does:"
	}
	add(purpose, l.purpose()...)
	add("Looked after:", l.keeper())
	if len(l.services) > 0 {
		add("Traffic from:", strings.Join(l.services, ", "))
	}
	add("Right now:", l.status()...)
	add("Changed by:", l.history())
	return out
}

// purposes say what an object is for, by kind: ports, hosts, keys. For a
// kind that runs pods this comes after its containers.
var purposes = map[string]func(*lesson) []string{
	audit.KindService:                 (*lesson).servicePurpose,
	audit.KindIngress:                 (*lesson).ingressPurpose,
	audit.KindPodDisruptionBudget:     (*lesson).budgetPurpose,
	audit.KindConfigMap:               (*lesson).keysPurpose,
	audit.KindSecret:                  (*lesson).keysPurpose,
	audit.KindCronJob:                 (*lesson).cronPurpose,
	audit.KindHorizontalPodAutoscaler: (*lesson).autoscalerPurpose,
}

// purpose is what the object is for.
func (l *lesson) purpose() []string {
	kind := audit.Str(l.obj, "kind")
	var out []string
	spec, _ := audit.PodSpec(kind, l.obj)
	for _, c := range audit.Maps(spec["containers"]) {
		out = append(out, containerLine(c))
	}
	if more := purposes[kind]; more != nil {
		out = append(out, more(l)...)
	}
	return out
}

func containerLine(c map[string]any) string {
	line := fmt.Sprintf("container %s, image %s", audit.Str(c, "name"), audit.Str(c, "image"))
	var ports []string
	for _, p := range audit.Maps(c["ports"]) {
		if n, ok := audit.Number(p["containerPort"]); ok {
			ports = append(ports, strconv.FormatInt(n, 10))
		}
	}
	if len(ports) > 0 {
		line += ", port " + strings.Join(ports, ", ")
	}
	return line
}

func (l *lesson) servicePurpose() []string {
	typ := audit.Str(l.obj, "spec", "type")
	if typ == "ExternalName" {
		return []string{"ExternalName, an alias for " + audit.Str(l.obj, "spec", "externalName")}
	}
	var ports []string
	for _, p := range audit.Maps(audit.Dig(l.obj, "spec", "ports")) {
		ports = append(ports, fmt.Sprintf("%v to %v", p["port"], p["targetPort"]))
	}
	if len(ports) > 0 {
		typ += ", port " + strings.Join(ports, ", ")
	}
	if sel := selectorQuery(map[string]any{"matchLabels": audit.Dig(l.obj, "spec", "selector")}); sel != "" {
		return []string{typ + ", to pods with " + sel}
	}
	return []string{typ + ", without a selector, so something else manages its endpoints"}
}

func (l *lesson) ingressPurpose() []string {
	var out []string
	for _, r := range audit.Maps(audit.Dig(l.obj, "spec", "rules")) {
		host := audit.Str(r, "host")
		if host == "" {
			host = "any host"
		}
		for _, p := range audit.Maps(audit.Dig(r, "http", "paths")) {
			out = append(out, fmt.Sprintf("sends %s%s to service/%s", host, audit.Str(p, "path"), audit.Str(p, "backend", "service", "name")))
		}
	}
	return out
}

func (l *lesson) budgetPurpose() []string {
	var out []string
	for _, f := range []string{"minAvailable", "maxUnavailable"} {
		if v := audit.Dig(l.obj, "spec", f); v != nil {
			out = append(out, fmt.Sprintf("limits evictions of pods with %s to %s %v", selectorQuery(audit.Dig(l.obj, "spec", "selector")), f, v))
		}
	}
	return out
}

// keysPurpose counts the keys of a ConfigMap or a Secret and shows none.
func (l *lesson) keysPurpose() []string {
	data, _ := l.obj["data"].(map[string]any)
	binary, _ := l.obj["binaryData"].(map[string]any)
	return []string{"holds " + count(len(data)+len(binary), "key")}
}

func (l *lesson) cronPurpose() []string {
	return []string{"schedule " + audit.Str(l.obj, "spec", "schedule")}
}

func (l *lesson) autoscalerPurpose() []string {
	low, ok := audit.Number(audit.Dig(l.obj, "spec", "minReplicas"))
	if !ok {
		low = 1
	}
	return []string{fmt.Sprintf("scales %s/%s between %d and %v replicas", strings.ToLower(audit.Str(l.obj, "spec", "scaleTargetRef", "kind")),
		audit.Str(l.obj, "spec", "scaleTargetRef", "name"), low, audit.Dig(l.obj, "spec", "maxReplicas"))}
}

// keeper is who brings the object back to its declared state.
func (l *lesson) keeper() string {
	var out []string
	if len(l.owners) > 0 {
		out = append(out, "owned by "+strings.Join(l.owners, ", which is owned by "))
	}
	label := func(key string) string { return audit.Str(l.obj, "metadata", "labels", key) }
	annotation := func(key string) string { return audit.Str(l.obj, "metadata", "annotations", key) }
	switch {
	case annotation("meta.helm.sh/release-name") != "":
		out = append(out, "installed by the Helm release "+annotation("meta.helm.sh/release-name")+", whose next upgrade can undo manual changes")
	case annotation("argocd.argoproj.io/tracking-id") != "":
		app, _, _ := strings.Cut(annotation("argocd.argoproj.io/tracking-id"), ":")
		out = append(out, "synced by the Argo CD application "+app+", which can undo manual changes")
	case label("kustomize.toolkit.fluxcd.io/name") != "":
		out = append(out, "applied by the Flux Kustomization "+label("kustomize.toolkit.fluxcd.io/name")+", which can undo manual changes")
	case label("app.kubernetes.io/managed-by") != "":
		out = append(out, "managed by "+label("app.kubernetes.io/managed-by")+", according to its label")
	}
	if len(out) > 0 {
		return strings.Join(out, "; ")
	}
	switch kind := audit.Str(l.obj, "kind"); kind {
	case audit.KindPod:
		return "nobody. No controller owns this pod, so nothing recreates it if it is deleted"
	case audit.KindDeployment, audit.KindStatefulSet, audit.KindDaemonSet, audit.KindReplicaSet, audit.KindJob, audit.KindCronJob:
		return "Kubernetes itself keeps its pods running; nothing owns the " + strings.ToLower(kind)
	}
	return "nothing owns it"
}

// states say in one line how an object is doing, by kind; "" is nothing to
// say.
var states = map[string]func(*lesson) string{
	audit.KindDeployment:              (*lesson).replicasState,
	audit.KindStatefulSet:             (*lesson).replicasState,
	audit.KindReplicaSet:              (*lesson).replicasState,
	audit.KindDaemonSet:               (*lesson).daemonSetState,
	audit.KindJob:                     (*lesson).jobState,
	audit.KindCronJob:                 (*lesson).cronJobState,
	audit.KindPod:                     (*lesson).podState,
	audit.KindService:                 (*lesson).serviceState,
	audit.KindHorizontalPodAutoscaler: (*lesson).autoscalerState,
	audit.KindPersistentVolumeClaim:   (*lesson).phase,
	"PersistentVolume":                (*lesson).phase,
	audit.KindNamespace:               (*lesson).phase,
	audit.KindPodDisruptionBudget:     (*lesson).budgetState,
	audit.KindNode:                    (*lesson).nodeState,
}

// num is a number in the object, 0 when it is not there.
func (l *lesson) num(path ...any) int64 {
	n, _ := audit.Number(audit.Dig(l.obj, path...))
	return n
}

// is reports a boolean in the object that is set to true.
func (l *lesson) is(path ...any) bool {
	b, _ := audit.Dig(l.obj, path...).(bool)
	return b
}

// status is what is happening to the object now.
func (l *lesson) status() []string {
	var out []string
	if state := states[audit.Str(l.obj, "kind")]; state != nil {
		if line := state(l); line != "" {
			out = append(out, line)
		}
	}
	if g, seen := l.num("metadata", "generation"), l.num("status", "observedGeneration"); seen > 0 && seen < g {
		out = append(out, "its controller has not processed the latest change yet")
	}
	out = append(out, badConditions(l.obj)...)
	out = append(out, podTroubles(l.pods)...)
	switch {
	case len(out) > 0:
		return out
	case l.obj["status"] == nil:
		return []string{"it reports no status"}
	}
	return []string{"its status shows no problem he recognizes"}
}

func (l *lesson) replicasState() string {
	want, ok := audit.Number(audit.Dig(l.obj, "spec", "replicas"))
	if !ok {
		want = 1
	}
	line := fmt.Sprintf("%d of %d replicas ready", l.num("status", "readyReplicas"), want)
	if audit.Str(l.obj, "kind") != audit.KindReplicaSet {
		line += fmt.Sprintf(", %d on the latest revision", l.num("status", "updatedReplicas"))
	}
	if l.is("spec", "paused") {
		line += ", rollout paused"
	}
	return line
}

func (l *lesson) daemonSetState() string {
	return fmt.Sprintf("ready on %d of %d nodes, %d on the latest revision",
		l.num("status", "numberReady"), l.num("status", "desiredNumberScheduled"), l.num("status", "updatedNumberScheduled"))
}

func (l *lesson) jobState() string {
	return fmt.Sprintf("%d active, %d succeeded, %d failed",
		l.num("status", "active"), l.num("status", "succeeded"), l.num("status", "failed"))
}

func (l *lesson) cronJobState() string {
	active, _ := audit.Dig(l.obj, "status", "active").([]any)
	line := count(len(active), "job") + " running, never started one yet"
	if at, err := time.Parse(time.RFC3339, audit.Str(l.obj, "status", "lastScheduleTime")); err == nil {
		line = count(len(active), "job") + " running, last started " + ago(l.now.Sub(at))
	}
	if l.is("spec", "suspend") {
		line += ", suspended"
	}
	return line
}

func (l *lesson) podState() string {
	if node := audit.Str(l.obj, "spec", "nodeName"); node != "" {
		return l.phase() + " on " + node
	}
	return l.phase() + ", not on any node"
}

func (l *lesson) serviceState() string {
	switch {
	case !l.sliced:
		return ""
	case l.ready == 0:
		return "no ready endpoints, so nothing answers behind it"
	}
	return count(l.ready, "ready endpoint")
}

func (l *lesson) autoscalerState() string {
	return fmt.Sprintf("%s, %d wanted", count(int(l.num("status", "currentReplicas")), "replica"), l.num("status", "desiredReplicas"))
}

func (l *lesson) phase() string { return audit.Str(l.obj, "status", "phase") }

func (l *lesson) budgetState() string {
	return fmt.Sprintf("%d of %d pods healthy, %s allowed now", l.num("status", "currentHealthy"),
		l.num("status", "expectedPods"), count(int(l.num("status", "disruptionsAllowed")), "eviction"))
}

func (l *lesson) nodeState() string {
	line := "kubelet " + audit.Str(l.obj, "status", "nodeInfo", "kubeletVersion")
	if l.is("spec", "unschedulable") {
		line += ", cordoned"
	}
	return line
}

// problems are well-known conditions and the status that makes each of them
// a problem. Other conditions are left out: nothing says which way they
// point.
var problems = map[string]bool{
	"Available": false, "Progressing": false, "Ready": false, "PodScheduled": false,
	"Initialized": false, "AbleToScale": false, "ScalingActive": false,
	"ReplicaFailure": true, "MemoryPressure": true, "DiskPressure": true, "PIDPressure": true,
	"NetworkUnavailable": true, "Failed": true, "Stalled": true,
}

// badConditions are the conditions that say something is wrong, in the
// words of whoever set them.
func badConditions(obj map[string]any) []string {
	var out []string
	for _, c := range audit.Maps(audit.Dig(obj, "status", "conditions")) {
		typ, status, reason := audit.Str(c, "type"), audit.Str(c, "status"), audit.Str(c, "reason")
		bad, known := problems[typ]
		holds, err := strconv.ParseBool(status) // an error is Unknown
		if !known || err == nil && holds != bad || reason == "PodCompleted" {
			continue
		}
		line := typ + " is " + status
		if reason != "" {
			line += " (" + reason + ")"
		}
		if msg := audit.Str(c, "message"); msg != "" {
			line += ": " + clean(msg)
		}
		out = append(out, line)
	}
	return out
}

// maxTroubles bounds how many containers with problems are listed.
const maxTroubles = 5

// podTroubles are waiting, failed and restarted containers.
func podTroubles(pods []map[string]any) []string {
	var out []string
	for _, p := range pods {
		containers := append(audit.Maps(audit.Dig(p, "status", "initContainerStatuses")),
			audit.Maps(audit.Dig(p, "status", "containerStatuses"))...)
		for _, c := range containers {
			if t := containerTrouble(c); t != "" {
				out = append(out, fmt.Sprintf("pod %s, container %s: %s", audit.Str(p, "metadata", "name"), audit.Str(c, "name"), t))
			}
		}
	}
	if more := len(out) - maxTroubles; more > 0 {
		out = append(out[:maxTroubles], count(more, "more container")+" with problems")
	}
	return out
}

// containerTrouble is what is wrong with a container, or "".
func containerTrouble(c map[string]any) string {
	var parts []string
	if r := audit.Str(c, "state", "waiting", "reason"); r != "" && r != "PodInitializing" {
		parts = append(parts, "waiting, "+r)
	}
	if n, _ := audit.Number(audit.Dig(c, "state", "terminated", "exitCode")); n != 0 {
		parts = append(parts, fmt.Sprintf("exited with code %d", n))
	}
	if n, _ := audit.Number(c["restartCount"]); n > 0 {
		text := "restarted " + count(int(n), "time")
		if r := audit.Str(c, "lastState", "terminated", "reason"); r != "" {
			code, _ := audit.Number(audit.Dig(c, "lastState", "terminated", "exitCode"))
			text += fmt.Sprintf(", last exit code %d (%s)", code, r)
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "; ")
}

// history says which tools changed the object, and what makes a change look
// like yours. It does not claim more than managedFields can show.
func (l *lesson) history() string {
	if len(l.changes) == 0 {
		return "unknown; managedFields say nothing about it"
	}
	var parts []string
	for i, c := range l.changes {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("%d more", len(l.changes)-i))
			break
		}
		part := clean(c.manager)
		if !c.at.IsZero() {
			part += " on " + c.at.UTC().Format("2006-01-02 15:04 UTC")
		}
		if n := len(c.fields); n > 3 {
			part += fmt.Sprintf(" (%s and %d more)", strings.Join(c.fields[:3], ", "), n-3)
		} else if n > 0 {
			part += " (" + strings.Join(c.fields, ", ") + ")"
		}
		parts = append(parts, part)
	}
	text := strings.Join(parts, "; ")
	if l.yours != nil {
		text += fmt.Sprintf(". You ran `%s` that day in a session with him, so the change by %s is probably yours", l.yours.verb, l.yours.manager)
	}
	return text
}

// clean keeps text from the cluster on one line and free of escape codes.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			return ' '
		}
		return r
	}, s)
}

// ago writes a duration as people do.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "less than a minute ago"
	case d < time.Hour:
		return count(int(d.Minutes()), "minute") + " ago"
	case d < 48*time.Hour:
		return count(int(d.Hours()), "hour") + " ago"
	}
	return count(int(d.Hours()/24), "day") + " ago"
}
