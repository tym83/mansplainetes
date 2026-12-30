//go:build !js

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
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// runForwardingSignals runs cmd and passes SIGINT, SIGTERM and SIGHUP on to
// it instead of dying first, so kubectl gets to clean up and its exit
// status is what the caller sees.
func runForwardingSignals(cmd *exec.Cmd) error {
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		return err //nolint:wrapcheck // the caller reads the exit status from it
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
	return err //nolint:wrapcheck // see above
}

// exitStatus is how kubectl ended, when it ran at all: its own exit code, or
// 128 plus the signal number when a signal killed it.
func exitStatus(err error) (code int, signaled, exited bool) {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return 0, false, false
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), true, true
	}
	return exit.ExitCode(), false, true
}
