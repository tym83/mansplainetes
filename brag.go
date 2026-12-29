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
	"cmp"
	"fmt"
	"sort"
	"strings"
	"time"
)

const bragUsage = `Usage: mansplainctl brag [-o json]

His self-assessment for the last 365 days, and below it the statistics it
is based on. Only commands you ran while he was talking are counted.

  -o, --output  json: the statistics only, without him
`

// keptDays is how long a day's counters are kept, and what brag covers.
const keptDays = 365

// tally is how many commands with one verb worked and failed on one day.
type tally struct {
	OK     int `json:"ok"`
	Failed int `json:"failed"`
}

// counters are all he keeps for brag: days, kubectl verbs and numbers.
type counters struct {
	Days map[string]map[string]tally `json:"days"`
}

// kubectlVerbs are the verbs he counts by name. Everything else, such as a
// plugin or a typing mistake, is counted as "other", so that nothing you
// typed ends up in the file.
var kubectlVerbs = map[string]bool{}

func init() {
	for v := range strings.FieldsSeq(`annotate api-resources api-versions apply attach auth autoscale
		certificate cluster-info completion config cordon cp create debug delete describe diff drain
		edit events exec explain expose get kustomize label logs patch plugin port-forward proxy
		replace rollout run scale set taint top uncordon version wait`) {
		kubectlVerbs[v] = true
	}
}

// Count adds a command with this verb to today's numbers.
// A command stopped by a signal is neither.
func (e *Expert) Count(args []string, result tally) {
	verb, _ := Parse(args)
	if !kubectlVerbs[verb] {
		verb = "other"
	}
	oldest := e.now().AddDate(0, 0, 1-keptDays).Format(time.DateOnly)
	// Losing a count is better than bothering anyone about it.
	_ = updateState(e.Counters, func(c *counters) bool {
		if c.Days == nil {
			c.Days = map[string]map[string]tally{}
		}
		today := e.today()
		if c.Days[today] == nil {
			c.Days[today] = map[string]tally{}
		}
		t := c.Days[today][verb]
		t.OK += result.OK
		t.Failed += result.Failed
		c.Days[today][verb] = t
		for day := range c.Days {
			if day < oldest {
				delete(c.Days, day)
			}
		}
		return true
	})
}

// year is what the counters add up to.
type year struct {
	From       string    `json:"from"`
	To         string    `json:"to"`
	Since      string    `json:"countingSince,omitempty"` // the first day with anything counted
	Worked     int       `json:"worked"`
	Failed     int       `json:"failed"`
	ActiveDays int       `json:"activeDays"`
	BusiestDay string    `json:"busiestDay,omitempty"`
	Busiest    int       `json:"busiestDayCommands"`
	Verbs      []verbRow `json:"verbs"`
}

type verbRow struct {
	Verb   string `json:"verb"`
	Worked int    `json:"worked"`
	Failed int    `json:"failed"`
}

// Year adds up the last keptDays days.
func (e *Expert) Year() year {
	y := year{From: e.now().AddDate(0, 0, 1-keptDays).Format(time.DateOnly), To: e.today(), Verbs: []verbRow{}}
	verbs := map[string]*verbRow{}
	days := readState[counters](e.Counters).Days
	for _, day := range sortedDays(days) {
		if day < y.From || day > y.To {
			continue
		}
		total := 0
		for verb, t := range days[day] {
			if verbs[verb] == nil {
				verbs[verb] = &verbRow{Verb: verb}
			}
			verbs[verb].Worked += t.OK
			verbs[verb].Failed += t.Failed
			y.Worked += t.OK
			y.Failed += t.Failed
			total += t.OK + t.Failed
		}
		if y.Since == "" {
			y.Since = day
		}
		y.ActiveDays++
		if total > y.Busiest {
			y.BusiestDay, y.Busiest = day, total
		}
	}
	for _, r := range verbs {
		y.Verbs = append(y.Verbs, *r)
	}
	sort.Slice(y.Verbs, func(i, j int) bool {
		a, b := y.Verbs[i], y.Verbs[j]
		if a.Worked+a.Failed != b.Worked+b.Failed {
			return a.Worked+a.Failed > b.Worked+b.Failed
		}
		return a.Verb < b.Verb
	})
	return y
}

func sortedDays(days map[string]map[string]tally) []string {
	out := make([]string, 0, len(days))
	for d := range days {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// brag is his year: what worked was him, what failed was your mood, and
// the numbers underneath say who typed it.
func (s *session) brag(args []string) int {
	var output string
	fs := newFlags("brag")
	for _, n := range []string{"o", "output"} {
		fs.StringVar(&output, n, "", "")
	}
	if code, done := s.parse(fs, args, bragUsage); done {
		return code
	}
	y := s.expert.Year()
	switch output {
	case outputJSON:
		if err := printJSON(y); err != nil {
			return s.fail("brag: %v", err)
		}
		return 0
	case "":
	default:
		return s.fail("brag: unknown output format %q; the only one is json", output)
	}
	s.introduce()
	s.farewell()
	s.say(s.expert.Brag(y))
	s.printYear(y)
	return 0
}

// Brag is his self-assessment.
func (e *Expert) Brag(y year) []string {
	out := []string{"MY YEAR, by me."}
	if y.Worked+y.Failed == 0 {
		return append(out, bragEmpty, bragRating[0])
	}
	claimed := 0
	for _, r := range y.Verbs {
		if r.Worked == 0 || claimed == 5 {
			continue
		}
		claimed++
		if b, ok := verbBrags[r.Verb]; ok {
			out = append(out, "- "+fmt.Sprintf(b.text, count(r.Worked, cmp.Or(b.noun, "time"))))
		} else if r.Verb != "other" {
			out = append(out, "- "+fmt.Sprintf(verbBrag, r.Verb, count(r.Worked, "time")))
		}
	}
	if y.Failed > 0 {
		out = append(out, "- "+fmt.Sprintf(e.pick(failureBrags), count(y.Failed, "time")))
	}
	return append(out, bragRating...)
}

// printYear is the part that is true.
func (s *session) printYear(y year) {
	s.print("What was counted, %s to %s:\n", y.From, y.To)
	if y.Worked+y.Failed == 0 {
		s.print("  nothing yet. Commands are counted while he is talking to you.\n")
		return
	}
	s.print("  %-14s %8s %8s\n", "VERB", "WORKED", "FAILED")
	for _, r := range y.Verbs {
		s.print("  %-14s %8d %8d\n", r.Verb, r.Worked, r.Failed)
	}
	s.print("  %-14s %8d %8d\n", "total", y.Worked, y.Failed)
	s.print("Days in use: %d. Counting since: %s. Busiest: %s, with %s.\n",
		y.ActiveDays, y.Since, y.BusiestDay, count(y.Busiest, "command"))
	s.print("You typed all of them. \"Failed\" means that kubectl exited with an error code.\n")
}
