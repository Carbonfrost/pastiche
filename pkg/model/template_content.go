// Copyright 2025, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"text/template"

	joehttpclient "github.com/Carbonfrost/joe-cli-http/httpclient"
	"github.com/Carbonfrost/joe-cli/extensions/expr/expander"
	"github.com/Carbonfrost/pastiche/pkg/internal/log"
	"github.com/Carbonfrost/pastiche/pkg/template/funcs"
)

type templateContent struct {
	contentSupport
	tpl string
}

type formContent struct {
	contentSupport
}

type Expander = expander.Interface

type objectContent struct {
	contentSupport
	value any
}

type contentSupport struct {
	form  url.Values
	scope *expanderScope
}

func newFormContent(form map[string][]string, scope *expanderScope) joehttpclient.Content {
	return &formContent{
		contentSupport{form: form, scope: scope},
	}
}

func newTemplateContent(body any, scope *expanderScope) joehttpclient.Content {
	if str, ok := body.(string); ok {
		return &templateContent{
			contentSupport: contentSupport{form: url.Values{}, scope: scope},
			tpl:            str,
		}
	}
	if body == nil {
		return nil
	}
	return &objectContent{
		contentSupport: contentSupport{form: url.Values{}, scope: scope},
		value:          body,
	}
}

func bodyToBytes(data any) []byte {
	if s, ok := data.(string); ok {
		return []byte(s)
	}
	result, _ := json.Marshal(data)
	return result
}

func (t *templateContent) Read() io.Reader {
	funcMap := template.FuncMap{}
	funcs.AddToFuncs(funcMap)
	funcs.AddVarResolver(funcMap, t.Expander())

	tpl, err := template.New("<body content>").
		Funcs(funcMap).Parse(t.tpl)

	if err != nil {
		log.Warn("error parsing template", err)
		return firstReadError{err}
	}

	data := map[string]any{}
	funcs.AddTo(data)

	var result bytes.Buffer
	err = tpl.Execute(&result, data)
	if err != nil {
		log.Warn("error executing template", err)
		return firstReadError{err}
	}

	return bytes.NewReader(result.Bytes())
}

type firstReadError struct {
	err error
}

func (f firstReadError) Read([]byte) (int, error) {
	return 0, f.err
}

func (t *objectContent) Read() io.Reader {
	var result bytes.Buffer
	expander := t.Expander()
	err := json.NewEncoder(&result).Encode(
		expandObject(t.value, expander),
	)
	if err != nil {
		log.Warn("error encoding body", err)
		return firstReadError{err}
	}

	return bytes.NewReader(result.Bytes())
}

func (t *formContent) Read() io.Reader {
	expander := t.Expander()
	values := expandObject(t.form, expander).(url.Values)

	return strings.NewReader(values.Encode())
}

// Expander obtains the expander for the content, which is the same as the
// expander for the rest of the request except that it can refer to the form
func (t *contentSupport) Expander() Expander {
	return t.scope.expander(t.form)
}

func (t *contentSupport) Set(name, value string) error {
	t.form.Add(name, value)
	return nil
}

func (t *contentSupport) SetFile(name, file io.Reader) error {
	panic("not impl")
}

func (t *contentSupport) Query() (url.Values, error) {
	panic("not impl")
}

func (t *contentSupport) ContentType() string {
	return ""
}

func (t *formContent) ContentType() string {
	return "application/x-www-form-urlencoded"
}

func (t *objectContent) ContentType() string {
	return "application/json"
}

func expandObject(v any, e Expander) any {
	switch value := v.(type) {
	case nil:
		return nil
	case string:
		// expandAny preserves the underlying type of the value from the expander if
		// the expansion expression is not actually a string interpolation
		return expandAny(value, e)
	case map[string]any:
		newValues := map[string]any{}
		for k, v := range value {
			// TODO Support expanding keys too
			newValues[k] = expandObject(v, e)
		}
		return newValues
	case []any:
		newValues := make([]any, len(value))
		for i := range value {
			newValues[i] = expandObject(value[i], e)
		}
		return newValues
	case []string:
		newValues := make([]string, len(value))
		for i := range value {
			newValues[i] = expandString(value[i], e)
		}
		return newValues
	case http.Header:
		return http.Header(expandHeader(value, e))
	case url.Values:
		return url.Values(expandHeader(value, e))

	case map[string][]string:
		return expandHeader(value, e)
	default:
		return v
	}
}

func expandHeader(value map[string][]string, e Expander) map[string][]string {
	out := map[string][]string{}
	for k, v := range value {
		result := make([]string, len(v))
		for i, str := range v {
			result[i] = expandString(str, e)
		}
		out[k] = result
	}
	return out
}

func expandString(s string, e Expander) string {
	return compilePattern(s).Expand(e)
}

func expandAny(s string, e Expander) any {
	return compilePattern(s).ExpandAny(e)
}

func compilePattern(s string) *expander.Pattern {
	return expander.Compile(s, expander.SyntaxRecursive, expander.WithDelimiters("${", "}"))
}

func expandURLValues(u url.Values) expander.Func {
	return func(s string) any {
		if u.Has(s) {
			return strings.Join(u[s], ",")
		}
		return nil
	}
}

func expandAuth(a Auth, e Expander) Auth {
	switch auth := a.(type) {
	case *BasicAuth:
		return &BasicAuth{
			User:     expandString(auth.User, e),
			Password: expandString(auth.Password, e),
		}
	}
	return a
}

func expandLinks(links []Link, e Expander) []Link {
	for i := range links {
		if links[i].IsTemplate {
			links[i].HRefLang = expandString(links[i].HRefLang, e)
			links[i].Title = expandString(links[i].Title, e)
		}
	}
	return links
}
