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

// Package persona holds the lines he says wherever he says them: in
// mansplainctl, in the admission webhook and on a booting node.
package persona

import (
	"strings"

	"github.com/tym83/mansplainetes/audit"
)

// Openers start every unsolicited explanation.
var Openers = []string{
	"Well, actually,",
	"So, basically,",
	"As a senior engineer,",
	"Not to mansplain, but",
	"Okay, let me break this down for you:",
	"Great question you didn't ask.",
}

// Credits take credit for something that worked.
var Credits = []string{
	"You're welcome.",
	"See? It's easy once someone explains it properly.",
	"I'd have done it faster, but good job, sport.",
	"Told you.",
	"That worked because of what I said earlier.",
}

// Quips are what he has to say about each fact, by rule. The fact is true;
// the quip is his.
var Quips = map[string]string{
	"single-replica":          "I call that focus.",
	"floating-tag":            "Latest is the best version. Everyone knows that.",
	"no-memory-limit":         "Limits are for people who don't trust their code.",
	"no-requests":             "The scheduler should just know.",
	"no-cpu-request":          "It'll take what it needs. I do.",
	"no-memory-request":       "Memory is like my attention. There's always more somewhere.",
	"no-readiness-probe":      "It's ready when I say it's ready.",
	"no-liveness-probe":       "If it were dead, I'd know.",
	"privileged":              "I run everything privileged. I've always been privileged, and I've never noticed a problem.",
	"host-path":               "It's called making yourself at home.",
	"host-namespace":          "Boundaries? The node and I don't have those.",
	"dangerous-capability":    "I ask for every capability. I have most of them already.",
	"runs-as-root":            "I'm root everywhere. People love it.",
	audit.RulePlaintextSecret: "I keep mine on a sticky note. Same idea, better handwriting.",
	"wildcard-rbac":           "I gave myself the same role. Nobody objected. Nobody knew.",
	"removed-api":             "That's the API I learned on. They should have asked me before removing it.",
	"deprecated-api":          "Deprecated just means experienced.",
	"selector-mismatch":       "Close enough. I usually go by feel.",
	"service-no-target":       "It's talking and nobody is listening. That has never happened to me.",
	"service-port-missing":    "I'd have knocked on that port anyway. Confidently.",
	"ingress-no-service":      "I told everyone it's right through there. I didn't check.",
	"hpa-no-target":           "I also scale things that don't exist. My job title, for one.",
	"hpa-no-cpu-request":      "A percentage of nothing. I put one in every slide.",
	"hpa-fights-replicas":     "Two people setting the same number. Obviously mine is the right one.",
	"pdb-no-target":           "I protect plenty of people who never asked.",
	"pdb-blocks-drain":        "Nobody leaves until I've finished. I run meetings that way.",
	"no-disruption-budget":    "Drain them all at once. Like a bandage.",
	"duplicate-object":        "I repeat myself too. It helps people learn.",
}

// PMS is the PMS detector's verdict, always the same: Probably My Setup.
const PMS = "PMS: Probably My Setup."

// JoinOpener starts a new sentence with a capital letter after an opener
// that ends one ("Great question you didn't ask.").
func JoinOpener(opener, text string) string {
	if strings.HasSuffix(opener, ".") || strings.HasSuffix(opener, ":") {
		if r := []rune(text); len(r) > 0 && r[0] >= 'a' && r[0] <= 'z' {
			r[0] -= 'a' - 'A'
			text = string(r)
		}
	}
	return opener + " " + text
}
