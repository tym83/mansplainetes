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
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tym83/mansplainetes/audit"
	"github.com/tym83/mansplainetes/persona"
)

const always = "MANSPLAIN=always"

func (h *harness) cache(name string) string {
	return filepath.Join(h.home, ".cache", "mansplainetes", name)
}

func (h *harness) write(name, text string) string {
	h.t.Helper()
	p := filepath.Join(h.t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *harness) fire() {
	h.t.Helper()
	for range 2 {
		if r := h.run(nil, "report", "enough"); r.code != 0 {
			h.t.Fatalf("report: %+v", r)
		}
	}
}

// His commands are his only as the first word, and never with MANSPLAIN=off.
func TestOwnCommandsOnlyAsFirstWord(t *testing.T) {
	h := newHarness(t)
	h.fake("echo \"kubectl $*\"\n")
	for name := range ownCommands {
		if r := h.run([]string{"MANSPLAIN=off"}, name, "x"); r.stdout != "kubectl "+name+" x\n" || r.stderr != "" {
			t.Errorf("off, %s: %+v", name, r)
		}
		if r := h.run(nil, "-n", "x", name); r.stdout != "kubectl -n x "+name+"\n" {
			t.Errorf("%s as the last word: %+v", name, r)
		}
	}
	if f := h.files(); len(f) != 0 {
		t.Errorf("files written: %v", f)
	}
}

// In a pipe his commands print facts on stdout, nothing on stderr, and
// leave nothing on disk.
func TestOwnCommandsInAPipe(t *testing.T) {
	h := newHarness(t)
	h.fake(`case "$2 $3 $4" in "-o json pod/web") cat "$OBJ";; *) exit 1;; esac` + "\n")
	obj := h.write("pod.json", `{"kind":"Pod","metadata":{"name":"web","namespace":"shop"},"spec":{"nodeName":"n1","containers":[{"name":"c","image":"i:1"}]},"status":{"phase":"Running"}}`)
	for _, args := range [][]string{
		{"review", "-f", "audit/testdata/shop"}, {"review", "-f", "audit/testdata/tidy"}, {"brag"}, {"bingo"}, {"mentor", "pod/web"},
	} {
		r := h.run([]string{"OBJ=" + obj}, args...)
		if r.code != 0 || r.stderr != "" || r.stdout == "" || strings.Contains(r.stdout, "\033") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if f := h.files(); len(f) != 0 {
		t.Errorf("files written: %v", f)
	}
}

func TestReviewKeepsFactsAndQuipsApart(t *testing.T) {
	h := newHarness(t)
	h.fake("echo kubectl was called; exit 9\n")
	quiet := h.run(nil, "review", "-f", "audit/testdata/shop")
	loud := h.run([]string{always}, "review", "-f", "audit/testdata/shop")
	if loud.stdout != quiet.stdout || loud.code != 0 {
		t.Errorf("he changed the facts:\n%s\n%s", loud.stdout, quiet.stdout)
	}
	for _, want := range []string{
		"audit/testdata/shop/web.yaml:29: high: deployment/web: container \"agent\" is privileged",
		"[service-no-target]", "    Fix: ", "4 objects in 2 files: 7 high, 4 medium, 4 low.",
	} {
		if !strings.Contains(quiet.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, quiet.stdout)
		}
	}
	if strings.Count(loud.stderr, persona.Quips["no-liveness-probe"]) != 1 {
		t.Errorf("a quip must come once per rule:\n%s", loud.stderr)
	}
}

func TestReviewJSONAndExitCodes(t *testing.T) {
	h := newHarness(t)
	h.fake("exit 9\n")
	shop := []string{"review", "-f", "audit/testdata/shop"}
	r := h.run([]string{always}, append(shop, "-o", "json", "--fail-on=high")...)
	var report reviewReport
	if err := json.Unmarshal([]byte(r.stdout), &report); err != nil || r.stderr != "" || r.code != exitFindings {
		t.Fatalf("json: %v %+v", err, r)
	}
	if report.Objects != 4 || report.Summary["high"] != 7 || len(report.Findings) != 15 || report.Findings[0].Line == 0 {
		t.Errorf("report: %+v", report)
	}
	for _, q := range persona.Quips {
		if strings.Contains(r.stdout, q) {
			t.Errorf("a joke in the JSON: %q", q)
		}
	}
	clean := h.run(nil, "review", "-f", "audit/testdata/tidy", "-o=json", "--fail-on", "low")
	if clean.code != 0 || !strings.Contains(clean.stdout, `"findings": []`) || !strings.Contains(clean.stdout, `"errors": []`) {
		t.Errorf("clean: %+v", clean)
	}
	for _, tc := range []struct {
		args []string
		says string
	}{
		{[]string{"review"}, "-f FILE"},
		{[]string{"review", "web.yaml"}, "unexpected argument"},
		{[]string{"review", "-f", "x", "-o", "yaml"}, "json"},
		{[]string{"review", "-f", "x", "--fail-on", "sometimes"}, "high, medium or low"},
		{[]string{"review", "-f", "no-such-file.yaml"}, "no such file"},
		{[]string{"review", "-f", "hack"}, "no Kubernetes objects found"},
	} {
		if r := h.run(nil, tc.args...); r.code != 1 || !strings.Contains(r.stderr, tc.says) {
			t.Errorf("%v: %+v", tc.args, r)
		}
	}
	if r := h.run(nil, "review", "--help"); r.code != 0 || !strings.Contains(r.stdout, "--fail-on") {
		t.Errorf("help: %+v", r)
	}
}

// With nothing to find he still finds something, and says that it is taste.
func TestCleanReviewIsOnlyTaste(t *testing.T) {
	h := newHarness(t)
	h.fake("exit 9\n")
	r := h.run([]string{always}, "review", "-f", "audit/testdata/tidy")
	if r.code != 0 || !strings.Contains(r.stdout, "0 high, 0 medium, 0 low") ||
		!strings.Contains(r.stderr, tasteIntro) || !strings.Contains(r.stderr, tasteOutro) {
		t.Errorf("%+v", r)
	}
	for _, line := range tastes(audit.Loader{}.Load("audit/testdata/tidy")) {
		if strings.Contains(line, "%!") || line == "" {
			t.Errorf("taste: %q", line)
		}
	}
}

func TestEveryRuleHasAQuip(t *testing.T) {
	ruleName := regexp.MustCompile(`"([a-z]+(?:-[a-z]+)+)"`)
	rules := map[string]bool{}
	for _, f := range []string{"audit/review.go", "audit/apis.go", "audit/facts.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ruleName.FindAllStringSubmatch(string(b), -1) {
			rules[m[1]] = true
		}
	}
	for r := range rules {
		if r != "cluster-admin" && r != "read-only" && persona.Quips[r] == "" {
			t.Errorf("no quip for %q", r)
		}
	}
	if len(rules) < 20 {
		t.Errorf("only %d rules found in the source", len(rules))
	}
}

func TestCountersHoldOnlyDaysVerbsAndNumbers(t *testing.T) {
	h := newHarness(t)
	h.fake("[ \"$1\" != delete ]\n")
	for _, args := range [][]string{
		{"get", "pods", "-n", "payroll"}, {"get", "secret/db-password"}, {"delete", "deploy/payroll"}, {"hunter2"},
	} {
		h.run([]string{always}, args...)
	}
	b, err := os.ReadFile(h.cache("counters"))
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format(time.DateOnly)
	want := `{"days":{"` + today + `":{"delete":{"ok":0,"failed":1},"get":{"ok":2,"failed":0},"other":{"ok":1,"failed":0}}}}` + "\n"
	if string(b) != want {
		t.Errorf("counters: %s\nwant: %s", b, want)
	}
	r := h.run([]string{always}, "brag")
	for _, s := range []string{"Looked at things 2 times", "1 time"} {
		if !strings.Contains(r.stderr, s) {
			t.Errorf("brag, missing %q:\n%s", s, r.stderr)
		}
	}
	if !regexp.MustCompile(`total +3 +1\n`).MatchString(r.stdout) {
		t.Errorf("statistics:\n%s", r.stdout)
	}
	var y year
	if j := h.run([]string{always}, "brag", "-o", "json"); json.Unmarshal([]byte(j.stdout), &y) != nil || j.stderr != "" || y.Worked != 3 || y.Failed != 1 {
		t.Errorf("json: %+v", j)
	}
}

func TestYearForgetsOldDaysAndSurvivesDamage(t *testing.T) {
	e := expert(t)
	e.Counters = filepath.Join(t.TempDir(), "counters")
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	e.Now = func() time.Time { return now }
	e.Count([]string{"get", "pods"}, tally{OK: 1})
	now = now.AddDate(0, 0, keptDays-1)
	e.Count([]string{"apply", "-f", "x"}, tally{OK: 1})
	if y := e.Year(); y.Worked != 2 || y.ActiveDays != 2 || y.Since != "2026-01-01" {
		t.Errorf("last day of the year: %+v", y)
	}
	now = now.AddDate(0, 0, 1)
	e.Count([]string{"apply", "-f", "x"}, tally{Failed: 1})
	if y := e.Year(); y.Worked != 1 || y.Failed != 1 || y.Since == "2026-01-01" {
		t.Errorf("a day later: %+v", y)
	}
	if err := os.WriteFile(e.Counters, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Count([]string{"get", "pods"}, tally{OK: 1})
	if y := e.Year(); y.Worked != 1 {
		t.Errorf("after damage: %+v", y)
	}
}

func TestParallelCommandsAreAllCounted(t *testing.T) {
	defer func(was time.Duration) { lockPatience = was }(lockPatience)
	lockPatience = time.Minute
	e := expert(t)
	e.Counters = filepath.Join(t.TempDir(), "counters")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { e.Count([]string{"get"}, tally{OK: 1}) })
	}
	wg.Wait()
	if y := e.Year(); y.Worked != 20 {
		t.Errorf("counted %d of 20", y.Worked)
	}
}

const deploymentJSON = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","namespace":"shop","generation":2,
"managedFields":[
{"manager":"kubectl-client-side-apply","operation":"Update","time":"2026-12-01T10:00:00Z","fieldsV1":{"f:spec":{"f:replicas":{},"f:template":{}}}},
{"manager":"kubectl-edit","operation":"Update","time":"2026-12-02T10:00:00Z","fieldsV1":{"f:spec":{"f:paused":{}}}},
{"manager":"kube-controller-manager","operation":"Update","subresource":"status","time":"2026-12-03T10:00:00Z"}]},
"spec":{"replicas":3,"selector":{"matchLabels":{"app":"web"}},"template":{"metadata":{"labels":{"app":"web","v":"1"}},
"spec":{"containers":[{"name":"web","image":"nginx:1.29","ports":[{"containerPort":80}]}]}}},
"status":{"observedGeneration":2,"readyReplicas":2,"updatedReplicas":3,"conditions":[
{"type":"Available","status":"False","reason":"MinimumReplicasUnavailable","message":"no minimum\navailability"},{"type":"Progressing","status":"True"}]}}`

// mentorFake answers the reads mentor makes and records every call.
const mentorFake = `echo "$*" >>"$CALLS"
case "$*" in
*deployment/web*) cat "$OBJ" ;;
*services*) echo '{"items":[{"metadata":{"name":"web"},"spec":{"selector":{"app":"web"}}},{"metadata":{"name":"no"},"spec":{"selector":{"app":"x"}}},{"metadata":{"name":"bare"},"spec":{}}]}' ;;
*"pods -l app=web"*) echo '{"items":[{"metadata":{"name":"web-1"},"status":{"containerStatuses":[{"name":"web","restartCount":4,"state":{"waiting":{"reason":"CrashLoopBackOff"}},"lastState":{"terminated":{"reason":"Error","exitCode":7}}}]}}]}' ;;
*) echo 'Error from server (NotFound): deployments.apps "nope" not found' >&2; exit 3 ;;
esac
`

func TestMentorStatesFactsAndOnlyReads(t *testing.T) {
	h := newHarness(t)
	h.fake(mentorFake)
	calls := filepath.Join(t.TempDir(), "calls")
	env := []string{"OBJ=" + h.write("obj", deploymentJSON), "CALLS=" + calls, "TZ=UTC", always}
	r := h.run(env, "mentor", "deployment/web", "-n", "shop", "--context=lab")
	for _, want := range []string{
		"deployment/web in shop", "container web, image nginx:1.29, port 80", "Traffic from:  service/web\n",
		"2 of 3 replicas ready, 3 on the latest revision",
		"Available is False (MinimumReplicasUnavailable): no minimum availability",
		"pod web-1, container web: waiting, CrashLoopBackOff; restarted 4 times, last exit code 7 (Error)",
		"kubectl-edit on 2026-12-02 10:00 UTC (spec.paused); kubectl-client-side-apply on 2026-12-01",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	if r.code != 0 || strings.Contains(r.stdout, "probably yours") || strings.Contains(r.stderr, mentorOwnLine) {
		t.Errorf("claimed to be yours without a reason: %+v", r)
	}
	b, _ := os.ReadFile(calls)
	for l := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		if !strings.HasPrefix(l, "get -o json ") || !strings.Contains(l, "--context=lab") {
			t.Errorf("not a read in the chosen context: %q", l)
		}
	}

	// The same object after a session with `kubectl edit` on that day.
	if err := os.WriteFile(h.cache("counters"), []byte(`{"days":{"2026-12-02":{"edit":{"ok":1}},"2026-12-01":{"apply":{"failed":1}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r = h.run(env, "mentor", "deployment", "web")
	if !strings.Contains(r.stdout, "You ran `edit` that day") || !strings.Contains(r.stderr, mentorOwnLine) {
		t.Errorf("did not notice that it is yours: %+v", r)
	}

	r = h.run(env, "mentor", "deployment/nope")
	if r.code != 3 || r.stdout != "" || !strings.Contains(r.stderr, "NotFound") || !strings.Contains(r.stderr, persona.PMS) {
		t.Errorf("kubectl's failure: %+v", r)
	}
	for _, args := range [][]string{{"mentor"}, {"mentor", "pods"}, {"mentor", "pod/a", "pod/b"}, {"mentor", "pod/a", "-o", "yaml"}, {"mentor", "pod/a,b"}, {"mentor", "pod/a", "-n"}} {
		if r := h.run(env, args...); r.code != 1 || r.stdout != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestMentorNeverShowsSecretValues(t *testing.T) {
	h := newHarness(t)
	h.fake(`echo '{"kind":"Secret","metadata":{"name":"db","namespace":"shop","annotations":{"kubectl.kubernetes.io/last-applied-configuration":"aHVudGVyMg=="}},"data":{"password":"aHVudGVyMg=="}}'` + "\n")
	r := h.run([]string{always}, "mentor", "secret/db")
	if !strings.Contains(r.stdout, "holds 1 key\n") || strings.Contains(r.stdout+r.stderr, "aHVudGVyMg") {
		t.Errorf("%+v", r)
	}
}

func TestBingoClosesOnlyWhatHeSaid(t *testing.T) {
	h := newHarness(t)
	h.fake("echo 'Error from server (Forbidden): no' >&2; exit 1\n")
	h.run([]string{always}, "get", "pods")
	c := readState[card](h.cache("bingo"))
	for _, id := range []string{"introduced", "pms-detector", "wrote-rbac", "blamed-mood"} {
		if c.Done[id] == "" {
			t.Errorf("%s did happen: %v", id, c.Done)
		}
	}
	for _, id := range []string{"took-credit", "wrong-name", "delete-tip", "bragged", "reviewed"} {
		if c.Done[id] != "" {
			t.Errorf("%s did not happen", id)
		}
	}
	r := h.run([]string{always}, "bingo")
	if again := h.run(nil, "bingo"); again.stdout != r.stdout {
		t.Errorf("the card is dealt anew each time:\n%s\n%s", r.stdout, again.stdout)
	}
	if strings.Count(r.stdout, "[X]") != len(c.Done) || strings.Contains(r.stdout, "BINGO") {
		t.Errorf("card:\n%s", r.stdout)
	}
	if n := h.run([]string{always, "MANSPLAIN_SEED=2"}, "bingo", "--new"); strings.Count(n.stdout, "[X]") != 1 {
		t.Errorf("a new card keeps only his introduction:\n%s", n.stdout)
	}
}

func TestMentorOnOtherKinds(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ obj, want string }{
		{
			`{"kind":"PodDisruptionBudget","spec":{"maxUnavailable":1,"selector":{"matchLabels":{"app":"web"}}},"status":{"currentHealthy":3,"expectedPods":3,"disruptionsAllowed":1}}`,
			"3 of 3 pods healthy, 1 eviction allowed now",
		},
		{`{"kind":"CronJob","spec":{"schedule":"0 3 * * *","suspend":true},"status":{"lastScheduleTime":"2026-12-29T03:00:00Z"}}`, "0 jobs running, last started 9 hours ago, suspended"},
		{`{"kind":"HorizontalPodAutoscaler","spec":{"maxReplicas":5,"scaleTargetRef":{"kind":"Deployment","name":"web"}},"status":{"currentReplicas":1,"desiredReplicas":3}}`, "between 1 and 5 replicas"},
		{`{"kind":"Node","status":{"nodeInfo":{"kubeletVersion":"v1.38.0"},"conditions":[{"type":"Ready","status":"Unknown","reason":"NodeStatusUnknown"},{"type":"DiskPressure","status":"False"}]}}`, "Ready is Unknown (NodeStatusUnknown)"},
		{`{"kind":"Widget","status":{"mood":"fine"}}`, "no problem he recognizes"},
		{`{"kind":"Pod","status":{"phase":"Succeeded","conditions":[{"type":"Ready","status":"False","reason":"PodCompleted"}]}}`, "Succeeded, not on any node"},
		{`{"kind":"ReplicaSet","metadata":{"ownerReferences":[{"controller":true,"apiVersion":"apps/v1","kind":"Deployment","name":"web"}]}}`, "owned by deployment/web"},
		{`{"kind":"Deployment","metadata":{"annotations":{"meta.helm.sh/release-name":"shop"}}}`, "the Helm release shop"},
	} {
		var obj map[string]any
		if err := json.Unmarshal([]byte(tc.obj), &obj); err != nil {
			t.Fatal(err)
		}
		l := &lesson{obj: obj, now: now}
		l.look(func(...string) map[string]any { return nil })
		var text []string
		for _, f := range l.facts() {
			text = append(text, f.text)
		}
		if got := strings.Join(text, "\n"); !strings.Contains(got, tc.want) || strings.Contains(got, "PodCompleted") {
			t.Errorf("missing %q in:\n%s", tc.want, got)
		}
	}
}

// Every square can be closed by something he really says.
func TestEverySquareCanClose(t *testing.T) {
	if len(habits) != cardSize*cardSize-1 {
		t.Fatalf("%d habits", len(habits))
	}
	said := []string{reportHint, stolenIdea, "Running PMS detector... detected: PMS.", fallbackExplanation, tasteIntro, tasteOutro, mentorOwnLine, "MY YEAR, by me."}
	for _, l := range [][]string{openers, interruptions, pronunciations, credits, blames, followUps, reviewIntro} {
		said = append(said, l...)
	}
	for _, x := range explanations {
		said = append(said, x)
	}
	for _, c := range causes {
		said = append(said, c.reason)
	}
	text := strings.Join(said, "\n")
	for _, h := range habits {
		for _, w := range h.said {
			if !strings.Contains(text, w) {
				t.Errorf("%s waits for %q, which he never says", h.id, w)
			}
		}
		if n := len(wrap(h.label, squareWidth-2)); n > 3 || len(h.said) == 0 {
			t.Errorf("%s: %d lines of label", h.id, n)
		}
	}
}

func TestBingoLineOffersAReport(t *testing.T) {
	e := expert(t)
	e.Card = filepath.Join(t.TempDir(), "bingo")
	e.FirstRun()
	row := card{Seed: 1}.layout()[10:15]
	if err := os.WriteFile(e.Card, []byte(`{"seed":1,"done":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, h := range row {
		if h.id == introduced.id {
			continue
		}
		if got := e.Mark(h.said[:1]); got != (i == len(row)-1) {
			t.Errorf("square %d: bingo %v", i, got)
		}
	}
	if l := readState[card](e.Card).lines(); len(l) != 1 || l[0] != "the third row" {
		t.Errorf("lines: %v", l)
	}

	h := newHarness(t)
	h.fake("echo ok\n")
	h.run([]string{always}, "get", "pods")
	b, _ := os.ReadFile(e.Card)
	if err := writeFile(h.cache("bingo"), b); err != nil {
		t.Fatal(err)
	}
	r := h.run([]string{always}, "bingo")
	if !strings.Contains(r.stdout, "BINGO: the third row") || !strings.Contains(r.stdout, "mansplainctl report") {
		t.Errorf("%s", r.stdout)
	}
	h.fire()
	r = h.run([]string{always}, "bingo")
	if !strings.Contains(r.stdout, "BINGO") || strings.Contains(r.stdout, "mansplainctl report") || !strings.Contains(r.stderr, gone) {
		t.Errorf("after he was fired: %+v", r)
	}
}

// Once he is fired the facts stay and he does not.
func TestAfterHeIsFired(t *testing.T) {
	h := newHarness(t)
	h.fake(mentorFake)
	env := []string{"OBJ=" + h.write("obj", deploymentJSON), "CALLS=" + os.DevNull, always}
	commands := [][]string{{"review", "-f", "audit/testdata/shop"}, {"review", "-f", "audit/testdata/shop", "-o", "json"}, {"brag"}, {"mentor", "deployment/web"}}
	before := map[string]string{}
	for _, c := range commands {
		before[strings.Join(c, " ")] = h.run(env[:2], c...).stdout
	}
	h.fire()
	files := h.files()
	for _, c := range commands {
		key := strings.Join(c, " ")
		r := h.run(env, c...)
		if r.stdout != before[key] {
			t.Errorf("%s: the facts changed", key)
		}
		want := "\033[2m" + gone + "\033[0m\n"
		if strings.HasSuffix(key, "json") {
			want = ""
		}
		if r.stderr != want || r.code != 0 {
			t.Errorf("%s: %+v", key, r)
		}
	}
	if r := h.run(env, "bingo", "--new"); r.code != 1 {
		t.Errorf("a new card for nobody: %+v", r)
	}
	if got := h.files(); len(got) != len(files) {
		t.Errorf("files written after he left: %v", got)
	}
}
