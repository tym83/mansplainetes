//go:build js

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
	"cmp"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/tym83/mansplainetes/lab/kubesim"
	"github.com/tym83/mansplainetes/webhook"
)

// In the browser lab there is no kubectl to start and no cluster to reach,
// so a simulated one answers. Everything around it is the code that runs in
// a terminal.

// exitError is a simulated kubectl that ended with an error.
type exitError int

func (exitError) Error() string { return "the simulated kubectl failed" }

func exitStatus(err error) (code int, signaled, exited bool) {
	exit, ok := errors.AsType[exitError](err)
	return int(exit), false, ok
}

func runForwardingSignals(cmd *exec.Cmd) error {
	home, _ := os.UserHomeDir()
	now := time.Now()
	// As the chart configures it, except that he does not keep quiet about
	// the same object for 10 minutes: here every command is a new process.
	m := webhook.NewMansplainer(0, now.UnixNano())
	code := kubesim.Run(kubesim.Options{
		Args: cmd.Args[1:], Stdin: cmd.Stdin, Stdout: cmd.Stdout, Stderr: cmd.Stderr, Now: now,
		Dir:        cmp.Or(os.Getenv("LAB_CLUSTERS"), "/clusters"),
		Kubeconfig: cmp.Or(os.Getenv("KUBECONFIG"), filepath.Join(home, ".kube", "config")),
		Webhook: &kubesim.Webhook{
			Label: "mansplainetes.dev/mode", Value: "on",
			Resources: []string{"pods", "services", "deployments", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs"},
			Review:    func(review []byte) []byte { return post(webhook.Handler(m), review) },
		},
	})
	if code != 0 {
		return exitError(code)
	}
	return nil
}

// post hands a request to a handler without a network in between.
func post(h http.Handler, body []byte) []byte {
	answer := &recorder{}
	h.ServeHTTP(answer, &http.Request{Method: http.MethodPost, URL: &url.URL{Path: "/mansplain"}, Body: io.NopCloser(bytes.NewReader(body))})
	return answer.Bytes()
}

type recorder struct {
	bytes.Buffer

	header http.Header
}

func (r *recorder) Header() http.Header {
	if r.header == nil {
		r.header = http.Header{}
	}
	return r.header
}

func (*recorder) WriteHeader(int) {}
