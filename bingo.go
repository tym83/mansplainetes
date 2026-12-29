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
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/term"
)

const bingoUsage = `Usage: mansplainctl bingo [--new]

Your bingo card of his habits. A square closes when he has done that to you,
in a command of yours, while he was talking.

  --new  throw this card away and deal another one
`

// cardSize is the side of the card; its middle square is his introduction.
const cardSize = 5

// habit is one square: what it says and the words that give him away. The
// words are looked for in what he has just said, so a square cannot close
// unless he said it.
type habit struct {
	id, label string
	said      []string
}

// introduced is the middle square. It is closed by his introduction, which
// he makes once, so it survives a new card.
var introduced = habit{"introduced", "Introduced himself. Nobody asked", nil}

var habits = []habit{
	{"well-actually", "\"Well, actually,\"", []string{"Well, actually,"}},
	{"not-to-mansplain", "\"Not to mansplain, but\"", []string{"Not to mansplain, but"}},
	{"senior-engineer", "\"As a senior engineer,\"", []string{"As a senior engineer,"}},
	{"interrupted", "Interrupted you", interruptions},
	{"pronunciation", "Corrected how you say Kubernetes", pronunciations[:2]},
	{"you-are-welcome", "\"You're welcome.\"", []string{"You're welcome."}},
	{"told-you", "\"Told you.\"", []string{"Told you."}},
	{"took-credit", "Took credit for your command", credits},
	{"stole-idea", "Your idea became his idea", []string{stolenIdea}},
	{"calm-down", "Told you to calm down", blames[:1]},
	{"blamed-mood", "Blamed your mood", blames},
	{"pms-detector", "Ran the PMS detector", []string{"Running PMS detector"}},
	{"wrote-rbac", "Wrote the RBAC from memory", []string{"I wrote the RBAC"}},
	{"wrong-name", "Gave you the wrong name", []string{"I told you the wrong name"}},
	{"his-laptop", "Pointed you at his laptop", []string{"at my laptop"}},
	{"no-idea-what", "Explained a verb he didn't know", []string{"and I'll explain it anyway"}},
	{"just-friendly", "\"Just being friendly\"", []string{reportHint}},
	{"double-text", "Texted twice, no reply", followUps},
	{"delete-tip", "A tip on how to delete", []string{"When I delete things"}},
	{"invented-rollout", "Invented rollouts", []string{"I pretty much invented"}},
	{"reviewed", "Reviewed your YAML", append([]string{tasteIntro}, reviewIntro...)},
	{"taste", "Found fault with nothing wrong", []string{tasteOutro}},
	{"bragged", "Put your work in his review", []string{"MY YEAR, by me."}},
	{"mentored", "Explained your object to you", []string{mentorOwnLine}},
}

// card is what is kept of the game: the seed that deals the squares and the
// day each habit was first seen. No command and no name is in it.
type card struct {
	Seed int64             `json:"seed"`
	Done map[string]string `json:"done"`
}

// layout deals the squares, row by row: in the order of a hash of the seed
// and the habit, which looks shuffled and is the same every time.
func (c card) layout() []habit {
	place := func(h habit) string {
		sum := sha256.Sum256([]byte(strconv.FormatInt(c.Seed, 10) + h.id))
		return string(sum[:])
	}
	out := slices.SortedFunc(slices.Values(habits), func(a, b habit) int { return strings.Compare(place(a), place(b)) })
	return slices.Insert(out, len(out)/2, introduced)
}

// lines are the names of the completed rows, columns and diagonals.
func (c card) lines() []string {
	squares := c.layout()
	names := []string{"first", "second", "third", "fourth", "fifth"}
	full := func(at func(i int) int) bool {
		for i := range cardSize {
			if c.Done[squares[at(i)].id] == "" {
				return false
			}
		}
		return true
	}
	var out []string
	for n := range cardSize {
		if full(func(i int) int { return n*cardSize + i }) {
			out = append(out, "the "+names[n]+" row")
		}
	}
	for n := range cardSize {
		if full(func(i int) int { return i*cardSize + n }) {
			out = append(out, "the "+names[n]+" column")
		}
	}
	if full(func(i int) int { return i * (cardSize + 1) }) || full(func(i int) int { return (i + 1) * (cardSize - 1) }) {
		out = append(out, "a diagonal")
	}
	return out
}

// deal fills in a card nobody has used yet.
func (e *Expert) deal(c *card) {
	if c.Done == nil {
		c.Done = map[string]string{}
		c.Seed = e.Rand.Int63()
	}
	if c.Done[introduced.id] == "" && e.Introduced() {
		c.Done[introduced.id] = e.today()
	}
}

// Mark closes the squares for what he has just said and reports whether
// that completed the first line on the card.
func (e *Expert) Mark(said []string) bool {
	text := strings.Join(said, "\n")
	var seen []string
	for _, h := range habits {
		for _, words := range h.said {
			if strings.Contains(text, words) {
				seen = append(seen, h.id)
				break
			}
		}
	}
	if len(seen) == 0 {
		return false
	}
	bingo := false
	_ = updateState(e.Card, func(c *card) bool {
		e.deal(c)
		before, changed := len(c.lines()), false
		for _, id := range seen {
			if c.Done[id] == "" {
				c.Done[id], changed = e.today(), true
			}
		}
		bingo = before == 0 && len(c.lines()) > 0
		return changed
	})
	return bingo
}

// Introduced reports whether he has ever introduced himself.
func (e *Expert) Introduced() bool {
	_, err := os.Stat(e.Seen)
	return e.Seen != "" && err == nil
}

// bingo shows the card.
func (s *session) bingo(args []string) int {
	var fresh bool
	fs := newFlags("bingo")
	fs.BoolVar(&fresh, "new", false, "")
	if code, done := s.parse(fs, args, bingoUsage); done {
		return code
	}
	s.introduce()
	s.farewell()
	if fresh && s.expert.Fired() {
		return s.fail("bingo: there is nobody left to fill a new card")
	}
	if fresh {
		if err := updateState(s.expert.Card, func(c *card) bool {
			*c = card{}
			s.expert.deal(c)
			return true
		}); err != nil {
			return s.fail("bingo: %v", err)
		}
	}
	c := readState[card](s.expert.Card)
	s.expert.deal(&c)
	s.say([]string{bingoRemark})
	highlight := func(cell string) string { return cell }
	if term.IsTerminal(int(os.Stdout.Fd())) {
		highlight = func(cell string) string { return "\033[7m" + cell + "\033[0m" }
	}
	s.print("%s", c.render(highlight))
	lines := c.lines()
	closed := 0
	for _, h := range c.layout() {
		if c.Done[h.id] != "" {
			closed++
		}
	}
	s.print("%d of %d squares closed.\n", closed, cardSize*cardSize)
	if len(lines) > 0 {
		s.print("BINGO: %s.\n", strings.Join(lines, ", "))
		if !s.expert.Fired() {
			s.print("That is enough for a complaint: mansplainctl report\n")
		}
	}
	return 0
}

const squareWidth = 14

// render draws the card. A closed square has an X in its corner, so the
// card reads the same without colors; highlight can add some.
func (c card) render(highlight func(cell string) string) string {
	const rows = 4
	rule := strings.Repeat("+"+strings.Repeat("-", squareWidth), cardSize) + "+\n"
	squares := c.layout()
	var b strings.Builder
	b.WriteString(rule)
	for r := range cardSize {
		row := squares[r*cardSize : (r+1)*cardSize]
		for l := range rows {
			for _, h := range row {
				cell := fmt.Sprintf(" %-*s", squareWidth-1, c.square(h, l))
				if c.Done[h.id] != "" {
					cell = highlight(cell)
				}
				b.WriteString("|" + cell)
			}
			b.WriteString("|\n")
		}
		b.WriteString(rule)
	}
	return b.String()
}

// square is one line of a square: its mark, then its label.
func (c card) square(h habit, line int) string {
	words := append([]string{"[ ]"}, wrap(h.label, squareWidth-2)...)
	if c.Done[h.id] != "" {
		words[0] = "[X]"
	}
	if line < len(words) {
		return words[line]
	}
	return ""
}

// wrap breaks text into lines of at most width characters.
func wrap(text string, width int) []string {
	var out []string
	line := ""
	for w := range strings.FieldsSeq(text) {
		switch {
		case line == "":
			line = w
		case len(line)+1+len(w) <= width:
			line += " " + w
		default:
			out = append(out, line)
			line = w
		}
	}
	return append(out, line)
}
