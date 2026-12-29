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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tym83/mansplainetes/audit"
	"github.com/tym83/mansplainetes/persona"
)

const reviewUsage = `Usage: mansplainctl review -f FILE|DIRECTORY|- [flags]

Reviews manifests without talking to a cluster. The findings are real; the
remarks around them are his, and appear only at a terminal.

  -f, --filename   file, directory or - for stdin; can be repeated
  -R, --recursive  read the subdirectories of a directory too
  -o, --output     json: findings only, without him
      --fail-on    high, medium or low: exit with code 2 when there is a
                   finding of that severity or worse

Exit codes: 0 reviewed, 1 something could not be read, 2 see --fail-on.
`

// outputJSON is the only value -o takes besides none.
const outputJSON = "json"

// exitFindings is the exit code for findings at or above --fail-on.
const exitFindings = 2

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// reviewReport is the output of review -o json.
type reviewReport struct {
	Files    int             `json:"files"`
	Objects  int             `json:"objects"`
	Findings []audit.Finding `json:"findings"`
	Summary  map[string]int  `json:"summary"`
	Skipped  []audit.Problem `json:"skipped"`
	Errors   []audit.Problem `json:"errors"`
}

// review reads manifests and says what is wrong with them.
func (s *session) review(args []string) int {
	var files multiFlag
	var recursive bool
	var output, failOn string
	fs := newFlags("review")
	for _, n := range []string{"f", "filename"} {
		fs.Var(&files, n, "")
	}
	for _, n := range []string{"R", "recursive"} {
		fs.BoolVar(&recursive, n, false, "")
	}
	for _, n := range []string{"o", "output"} {
		fs.StringVar(&output, n, "", "")
	}
	fs.StringVar(&failOn, "fail-on", "", "")
	if code, done := s.parse(fs, args, reviewUsage); done {
		return code
	}
	threshold := audit.Severity(failOn)
	switch {
	case len(files) == 0:
		return s.fail("review: name what to review with -f FILE, -f DIRECTORY or -f -")
	case output != "" && output != outputJSON:
		return s.fail("review: unknown output format %q; the only one is json", output)
	case failOn != "" && threshold.Rank() == 0:
		return s.fail("review: --fail-on takes high, medium or low, not %q", failOn)
	}

	set := audit.Loader{Recursive: recursive, Stdin: os.Stdin}.Load(files...)
	if len(set.Objects) == 0 && len(set.Errors) == 0 {
		set.Errors = append(set.Errors, audit.Problem{File: files.String(), Message: "no Kubernetes objects found"})
	}
	findings := set.Review()

	code := 0
	for _, f := range findings {
		if failOn != "" && f.Severity.Rank() >= threshold.Rank() {
			code = exitFindings
		}
	}
	if len(set.Errors) > 0 {
		code = 1
	}
	if output == outputJSON {
		if err := printJSON(newReviewReport(set, findings)); err != nil {
			return s.fail("review: %v", err)
		}
		return code
	}
	s.printReview(set, findings)
	return code
}

func newReviewReport(set *audit.Set, findings []audit.Finding) reviewReport {
	r := reviewReport{
		Files: set.Files, Objects: len(set.Objects), Findings: findings,
		Summary: map[string]int{}, Skipped: set.Skipped, Errors: set.Errors,
	}
	for _, sev := range []audit.Severity{audit.High, audit.Medium, audit.Low} {
		r.Summary[string(sev)] = 0
	}
	for _, f := range findings {
		r.Summary[string(f.Severity)]++
	}
	// Empty lists, not null: easier on whatever reads it.
	if r.Findings == nil {
		r.Findings = []audit.Finding{}
	}
	if r.Skipped == nil {
		r.Skipped = []audit.Problem{}
	}
	if r.Errors == nil {
		r.Errors = []audit.Problem{}
	}
	return r
}

// printReview prints the facts on stdout and lets him comment on stderr,
// once per rule.
func (s *session) printReview(set *audit.Set, findings []audit.Finding) {
	s.introduce()
	s.farewell()
	clean := len(findings) == 0 && len(set.Errors) == 0
	if clean {
		s.say([]string{tasteIntro})
	} else {
		s.say([]string{s.expert.pick(reviewIntro)})
	}
	for _, p := range set.Errors {
		fmt.Fprintln(os.Stderr, asInvoked("error: "+place(p)+": "+p.Message, s.name))
	}
	for _, p := range set.Skipped {
		fmt.Fprintln(os.Stderr, asInvoked("skipped: "+place(p)+": "+p.Message, s.name))
	}
	quipped := map[string]bool{}
	for _, f := range findings {
		s.print("%s:%d: %s: %s: %s [%s]\n    Fix: %s\n", f.File, f.Line, f.Severity, f.Object, f.Message, f.Rule, f.Fix)
		if q := persona.Quips[f.Rule]; q != "" && !quipped[f.Rule] {
			quipped[f.Rule] = true
			s.say([]string{"    " + q})
		}
	}
	if set.Partial() {
		s.print("Not everything could be read, so references between objects were not checked.\n")
	}
	r := newReviewReport(set, findings)
	s.print("%s in %s: %d high, %d medium, %d low.\n", count(r.Objects, "object"), count(r.Files, "file"),
		r.Summary["high"], r.Summary["medium"], r.Summary["low"])
	switch {
	case clean:
		s.say([]string{s.expert.pick(tastes(set)), tasteOutro})
	case len(findings) > 0:
		s.say([]string{s.expert.pick(reviewOutro)})
	}
}

// tastes are remarks about a manifest with nothing wrong in it. Even these
// go by what the files hold.
func tastes(set *audit.Set) []string {
	o := set.Objects[0]
	out := []string{
		fmt.Sprintf("I wouldn't have called it %s. I'd have worked my initials in.", o.Ref()),
		fmt.Sprintf("%s in %s? I'd have used a different number.", capitalize(count(len(set.Objects), "object")), count(set.Files, "file")),
	}
	if set.Commented {
		out = append(out, "You wrote comments. I prefer to explain things in person.")
	} else {
		out = append(out, "There isn't a single comment in it. I'd have left several, mostly about me.")
	}
	if n := len(audit.Labels(audit.Dig(o.Body, "metadata", "labels"))); n > 0 {
		out = append(out, fmt.Sprintf("%s on %s. I'd have gone with %d.", capitalize(count(n, "label")), o.Ref(), n+1))
	}
	return out
}

func place(p audit.Problem) string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d", p.File, p.Line)
	}
	return p.File
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("cannot write the JSON: %w", err)
	}
	return nil
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return fs
}

// parse reads the flags of one of his commands, which take no other
// arguments. done means that there is nothing left to do but exit.
func (s *session) parse(fs *flag.FlagSet, args []string, usage string) (code int, done bool) {
	err := fs.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		s.print("%s", usage)
		return 0, true
	case err != nil:
		return s.fail("%s: %v (see mansplainctl %s --help)", fs.Name(), err, fs.Name()), true
	case fs.NArg() > 0:
		return s.fail("%s: unexpected argument %q (see mansplainctl %s --help)", fs.Name(), fs.Arg(0), fs.Name()), true
	}
	return 0, false
}
