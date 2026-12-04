// Copyright 2025 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
package model

import (
	"io"
	"os"

	"github.com/Carbonfrost/joe-cli/extensions/expr/expander"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("newTemplateContent", func() {

	Describe("string body", func() {

		DescribeTable("examples", func(tpl, expected string) {
			c := newTemplateContent(tpl, varsScope(map[string]any{"found": "found", "v": "var"}))

			c.Set("v", "form")
			c.Set("multi", "value1")
			c.Set("multi", "value2")

			rendered, _ := io.ReadAll(c.Read())
			Expect(string(rendered)).To(Equal(expected))
		},
			Entry("var fallback literal", `{{ var "notfound" "fallback" }}`, "fallback"),
			Entry("var fallback var", `{{ var "notfound" "found" "fallback" }}`, "found"),
			Entry("form wins over var", `{{ var "v" }}`, `form`),
			Entry("form is comma-delimited", `{{ var "multi" }}`, `value1,value2`),

			Entry("base64 encode", `{{ .base64.Encode "secret" }}`, `c2VjcmV0`),
		)

		DescribeTable("errors", func(tpl, expected string) {
			// Suppress Stderr traces
			defer suppressStderr()()

			c := newTemplateContent(tpl, varsScope(map[string]any{"found": "found", "v": "var"}))

			_, err := io.ReadAll(c.Read())
			Expect(err).To(MatchError(ContainSubstring(expected)))
		},
			Entry("bad template", "{{ missing_func }}", `function "missing_func" not defined`),
			Entry("no variable names", "{{ var }}", "var/n requires at least one var name"),
			Entry("missing variable value", `{{ var "notfound" }}`, `var not found: "notfound"`),
		)

	})

	Describe("other body", func() {

		It("expands JSON representation", func() {
			data := map[string]any{
				"query": "GraphQL query",
				"variables": map[string]any{
					"token": "${var.sessionToken}",
					"p":     "${form.v}",
				},
			}

			c := newTemplateContent(data, varsScope(map[string]any{"sessionToken": "ABC"}))
			c.Set("v", "form")

			rendered, _ := io.ReadAll(c.Read())
			Expect(string(rendered)).To(MatchJSON(`{
			"query": "GraphQL query",
			"variables": {
				"token": "ABC",
				"p": "form"
			}
		}`))
		})

		It("expands JSON representation preserving arrays and maps", func() {
			data := map[string]any{
				"scopes": "${var.scopes}",
				"filter": "${var.filter}",
				"label":  "scopes: ${var.scopes}",
			}

			c := newTemplateContent(data, varsScope(map[string]any{
				"scopes": []any{"read", "write"},
				"filter": map[string]any{"kind": "user"},
			}))

			rendered, _ := io.ReadAll(c.Read())
			Expect(string(rendered)).To(MatchJSON(`{
				"scopes": ["read", "write"],
				"filter": {"kind": "user"},
				"label": "scopes: [read write]"
			}`))
		})

	})
})

var _ = Describe("bodyToBytes", func() {

	DescribeTable("examples", func(body any, expected string) {
		c := bodyToBytes(body)
		Expect(string(c)).To(Equal(expected))
	},
		Entry("string", "str", "str"),
		Entry("string literal", `"str"`, `"str"`),
		Entry("map", map[string]any{"a": 3, "b": 1}, `{"a":3,"b":1}`),
		Entry("list", []any{1, "b"}, `[1,"b"]`),
	)

})

var _ = Describe("expandObject", func() {

	DescribeTable("examples", func(body any, expected any) {
		c := expandObject(body, expander.Func(func(s string) any {
			switch s {
			case "var.value":
				return "value"
			case "var.list":
				return []any{"a", "b"}
			case "var.map":
				return map[string]any{"e": "f"}
			}
			return ""
		}))
		Expect(c).To(Equal(expected))
	},
		Entry("slice",
			[]any{"d", "${var.value}"},
			[]any{"d", "value"},
		),
		Entry("slice containing list value",
			[]any{"d", "${var.list}"},
			[]any{"d", []any{"a", "b"}},
		),
		Entry("map with list value",
			map[string]any{"d": "${var.list}"},
			map[string]any{"d": []any{"a", "b"}},
		),
		Entry("map with map value",
			map[string]any{"d": "${var.map}"},
			map[string]any{"d": map[string]any{"e": "f"}},
		),
		Entry("interpolated list value uses string interpolation",
			map[string]any{"d": "prefix ${var.list}"},
			map[string]any{"d": "prefix [a b]"},
		),
		Entry("header retains string interpolation",
			map[string][]string{"Prefer": {"${var.list}"}},
			map[string][]string{"Prefer": {"[a b]"}},
		),
		Entry("slice recursion",
			[]any{"d", []any{"${var.value}"}},
			[]any{"d", []any{"value"}},
		),
		Entry("map",
			map[string]any{"d": "${var.value}"},
			map[string]any{"d": "value"},
		),
		Entry("map recursion",
			map[string]any{"d": map[string]any{"e": "${var.value}"}},
			map[string]any{"d": map[string]any{"e": "value"}},
		),
		Entry("header",
			map[string][]string{"Prefer": {"1${var.value}", "2${var.value}"}},
			map[string][]string{"Prefer": {"1value", "2value"}},
		),
	)

})

var _ = Describe("newFormContent", func() {

	Describe("Read", func() {

		It("encodes as URL string", func() {
			form := map[string][]string{
				"client_id":     []string{"${var.client_id}"},
				"client_secret": []string{"${var.client_secret}"},
			}
			expected := "client_id=CLIENT_ID&client_secret=CLIENT_SECRET"
			c := newFormContent(form, varsScope(map[string]any{"client_id": "CLIENT_ID", "client_secret": "CLIENT_SECRET"}))

			rendered, _ := io.ReadAll(c.Read())
			Expect(string(rendered)).To(Equal(expected))
		})

	})

})

func suppressStderr() func() {
	orig := os.Stderr
	os.Stderr = nil
	return func() {
		os.Stderr = orig
	}
}

func varsScope(vars map[string]any) *expanderScope {
	return &expanderScope{vars: vars}
}
