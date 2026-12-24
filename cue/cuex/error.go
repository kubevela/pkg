/*
Copyright 2022 The KubeVela Authors.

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

package cuex

import (
	"fmt"

	"cuelang.org/go/cue"

	"github.com/kubevela/pkg/cue/util"
)

// ProviderNotFoundErr provider not found error
type ProviderNotFoundErr string

// Error .
func (e ProviderNotFoundErr) Error() string {
	return fmt.Sprintf("provider %s not found", string(e))
}

// ProviderFnNotFoundErr provider function not found error
type ProviderFnNotFoundErr struct {
	Provider, Fn string
}

// Error .
func (e ProviderFnNotFoundErr) Error() string {
	return fmt.Sprintf("function %s not found in provider %s", e.Fn, e.Provider)
}

// FunctionCallError error for executing provider function
type FunctionCallError struct {
	Path string
	// Value is the rendered call, for a caller that wants it. It is empty when
	// the value cannot be rendered. It is not part of Error, whose message is
	// shown in resource status.
	Value string
	Err   error
}

// Error names the call and what the provider reported.
func (e FunctionCallError) Error() string {
	s := "function call error"
	if e.Path != "" {
		s += " for " + e.Path
	}
	return s + ": " + e.Err.Error()
}

// NewFunctionCallError create a new error for executing resolved function call
func NewFunctionCallError(v cue.Value, err error) FunctionCallError {
	path := v.Path().String()
	s, e := util.ToString(v)
	if e != nil {
		// The value could not be rendered. Leave it out instead of
		// substituting the formatting error, which reads as though the
		// failure came from the value itself.
		s = ""
	}
	return FunctionCallError{Path: path, Value: s, Err: err}
}

// ResolveTimeoutErr error when Resolve process timeout
type ResolveTimeoutErr struct{}

// Error .
func (e ResolveTimeoutErr) Error() string {
	return "cuex compile resolve timeout"
}
