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

// Command mansplainctl is kubectl with a colleague who explains your own
// commands back to you, takes credit for what works, blames your emotions
// for what doesn't, and is wrong about why every single time.
//
// kubectl itself runs untouched. The colleague only ever talks on stderr,
// and only when stderr is a terminal, so pipes and scripts keep working.
package main

import (
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

const (
	// depthEnv counts how deeply mansplainctl is nested inside itself, e.g.
	// through a kubectl plugin that runs kubectl, which is him again.
	depthEnv = "MANSPLAIN_DEPTH"
	// maxDepth stops a wrapper that ends up calling itself in a loop.
	maxDepth = 8
	// tailSize is how much of kubectl's stderr he keeps to find the cause
	// of a failure; the rest only goes to the terminal.
	tailSize = 4096
	// waitDelay bounds how long he waits for kubectl's stderr to close
	// after kubectl exits, in case a background process inherited it.
	waitDelay = time.Second
)

// ownCommands are what he answers himself instead of passing it to kubectl.
var ownCommands = map[string]func(*session, []string) int{
	"report": (*session).report,
	"review": (*session).review,
	"brag":   (*session).brag,
	"mentor": (*session).mentor,
	"bingo":  (*session).bingo,
}

// session is one run of mansplainctl.
type session struct {
	expert    *Expert
	kubectl   string // path of the real kubectl
	depth     int    // how deeply he is nested inside himself
	name      string // how he was called: mansplainctl or kubectl mansplain
	listening bool   // a person is at the terminal
	talk      bool   // and he still works here
}

// say is him talking: on stderr, and only when somebody is there to hear
// it. What he has said is what the bingo card goes by.
func (s *session) say(lines []string) {
	if !s.talk {
		return
	}
	for _, l := range lines {
		fmt.Fprintf(os.Stderr, "\033[3;36m%s\033[0m\n", asInvoked(l, s.name))
	}
	if s.expert.Mark(lines) {
		fmt.Fprintf(os.Stderr, "\033[2m%s\033[0m\n", asInvoked(bingoHint, s.name))
	}
}

// introduce is said before the first thing he ever says.
func (s *session) introduce() {
	if s.talk && s.expert.FirstRun() {
		s.say(banner)
	}
}

// farewell tells a person whose command he used to answer that only the
// facts are left.
func (s *session) farewell() {
	if s.listening && s.expert.Fired() {
		fmt.Fprintf(os.Stderr, "\033[2m%s\033[0m\n", gone)
	}
}

// print writes facts to stdout, where he never talks.
func (s *session) print(format string, a ...any) {
	_, _ = io.WriteString(os.Stdout, asInvoked(fmt.Sprintf(format, a...), s.name))
}

// fail reports why a command of his did not work, in plain words.
func (s *session) fail(format string, a ...any) int {
	fmt.Fprintln(os.Stderr, asInvoked("mansplainctl "+fmt.Sprintf(format, a...), s.name))
	return 1
}

// report files a complaint, with or without saying what happened:
// mansplainctl report [what he did].
func (s *session) report(args []string) int {
	msg, ok := s.expert.Report(strings.Join(args, " "))
	_, _ = fmt.Fprintln(os.Stdout, msg)
	if !ok {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	depth, _ := strconv.Atoi(os.Getenv(depthEnv))
	if depth >= maxDepth {
		fmt.Fprintf(os.Stderr, "mansplainctl: called itself %d times in a row; set MANSPLAIN_KUBECTL to the real kubectl\n", depth)
		return 1
	}
	kubectl, err := resolveKubectl()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	off := os.Getenv("MANSPLAIN") == "off"
	expert := newExpert()
	// Nested calls come from scripts and plugins, not from the person.
	listening := !off && depth == 0 && shouldTalk()
	s := &session{
		expert: expert, kubectl: kubectl, depth: depth, name: commandName(os.Args[0]),
		listening: listening, talk: listening && !expert.Fired(),
	}
	// His own commands are his only as the first word, and with
	// MANSPLAIN=off they go to kubectl like everything else.
	if !off && len(args) >= 1 {
		if own, ok := ownCommands[args[0]]; ok {
			return own(s, args[1:])
		}
	}
	return s.passThrough(args)
}

// command prepares the real kubectl. Every kubectl he starts comes from
// here, on the terminal he was started on and marked as nested in him.
func command(kubectl string, depth int, args ...string) *exec.Cmd {
	cmd := exec.Command(kubectl, args...)
	cmd.Env = append(os.Environ(), depthEnv+"="+strconv.Itoa(depth+1))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.WaitDelay = waitDelay
	return cmd
}

// passThrough runs your command as you typed it, with him around it.
func (s *session) passThrough(args []string) int {
	expert, talk, say := s.expert, s.talk, s.say
	if talk {
		s.introduce()
		say(expert.Before(args))
	}
	cmd := command(s.kubectl, s.depth, args...)
	var tail tailBuffer
	if talk {
		cmd.Stderr = io.MultiWriter(os.Stderr, &tail)
	}
	err := runForwardingSignals(cmd)

	var exit *exec.ExitError
	switch {
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		if talk {
			expert.Count(args, tally{OK: 1})
			say(expert.AfterSuccess(args))
		}
		return 0
	case errors.As(err, &exit):
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		if talk {
			expert.Count(args, tally{Failed: 1})
			say(expert.AfterFailure(tail.String()))
		}
		return exit.ExitCode()
	default:
		fmt.Fprintln(os.Stderr, err)
		if talk {
			say(expert.AfterFailure(err.Error()))
		}
		return 1
	}
}

// resolveKubectl finds the kubectl to run and refuses to run itself, which
// happens when mansplainctl is installed as "kubectl" earlier in PATH.
func resolveKubectl() (string, error) {
	name := os.Getenv("MANSPLAIN_KUBECTL")
	if name == "" {
		name = "kubectl"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		// Let running it report the problem, as kubectl would be missing.
		return name, nil
	}
	if self, err := os.Executable(); err == nil && sameFile(self, path) {
		return "", fmt.Errorf("mansplainctl: %q resolves to mansplainctl itself (%s); "+
			"put the real kubectl earlier in PATH or point MANSPLAIN_KUBECTL at it", name, path)
	}
	return path, nil
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// runForwardingSignals runs cmd and passes SIGINT, SIGTERM and SIGHUP on to
// it instead of dying first, so kubectl gets to clean up and its exit
// status is what the caller sees.
func runForwardingSignals(cmd *exec.Cmd) error {
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				_ = cmd.Process.Signal(s)
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(done)
	return err
}

// tailBuffer keeps only the last tailSize bytes written to it.
type tailBuffer struct{ buf []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailSize {
		n := copy(t.buf, t.buf[len(t.buf)-tailSize:])
		t.buf = t.buf[:n]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// shouldTalk: MANSPLAIN=off silences him, MANSPLAIN=always makes him talk
// even into a pipe; otherwise he talks only to a person at a terminal.
func shouldTalk() bool {
	switch os.Getenv("MANSPLAIN") {
	case "off":
		return false
	case "always":
		return true
	}
	return terminal(os.Stderr)
}

// terminal reports a real terminal. A character device is not enough:
// /dev/null is one too, and "2>/dev/null" is a script, not a person.
func terminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

func newExpert() *Expert {
	seed := time.Now().UnixNano()
	if s, err := strconv.ParseInt(os.Getenv("MANSPLAIN_SEED"), 10, 64); err == nil {
		seed = s
	}
	e := &Expert{
		Rand:       rand.New(rand.NewSource(seed)),
		NoAdvances: os.Getenv("MANSPLAIN_ADVANCES") == "off",
	}
	if dir, err := os.UserCacheDir(); err == nil {
		e.History = filepath.Join(dir, "mansplainetes", "ideas")
		e.Reports = filepath.Join(dir, "mansplainetes", "hr-reports")
		e.Seen = filepath.Join(dir, "mansplainetes", "introduced")
		e.Counters = filepath.Join(dir, "mansplainetes", "counters")
		e.Card = filepath.Join(dir, "mansplainetes", "bingo")
	}
	return e
}
