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
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// lockPatience is how long he waits for another mansplainctl that is
// writing the same files. After that he forgets rather than hold you up.
// Tests wait longer: a busy machine is not what they are about.
var lockPatience = 300 * time.Millisecond

// readState reads a JSON file of his. A missing or damaged file reads as
// empty.
func readState[T any](path string) T {
	var v T
	b, err := os.ReadFile(path)
	if path == "" || err != nil || json.Unmarshal(b, &v) != nil {
		var empty T
		return empty
	}
	return v
}

// updateState changes a JSON file of his under a lock, so that commands
// running at the same time do not lose each other's counts. Nothing is
// written when change returns false.
func updateState[T any](path string, change func(*T) bool) error {
	if path == "" {
		return errors.New("there is no user cache directory to keep it in")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create his directory: %w", err)
	}
	unlock, err := lockDir(dir, lockPatience)
	if err != nil {
		return err
	}
	defer unlock()
	v := readState[T](path)
	if !change(&v) {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("cannot encode %s: %w", filepath.Base(path), err)
	}
	return writeFile(path, append(b, '\n'))
}

// writeFile replaces a file atomically.
func writeFile(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create his directory: %w", err)
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("cannot create a temporary file: %w", err)
	}
	_, werr := f.Write(b)
	err = errors.Join(werr, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name()) // best effort: only our own temp file
		return fmt.Errorf("cannot write %s: %w", filepath.Base(path), err)
	}
	return nil
}
