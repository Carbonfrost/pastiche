// Copyright 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Carbonfrost/pastiche/pkg/model"
	"github.com/onsi/gomega/types"
)

var _ = Describe("NewRequest", func() {

	Context("Headers", func() {

		DescribeTable("examples", func(expected types.GomegaMatcher) {
			resource := &model.ResolvedResource{
				Service: &model.Service{},
				Server: &model.Server{
					Headers: newHeader("T", "server"),
				},
				Endpoint: &model.Endpoint{
					Headers: newHeader("S", "endpoint", "E", "endpoint", "T", "X"),
				},
				Lineage: []*model.Resource{
					{
						Headers: newHeader("S", "parent", "U", "lineage2", "W", "lineage2", "T", "X"),
					},
					{
						Headers: newHeader("S", "child", "V", "lineage1", "W", "lineage1", "T", "X"),
					},
				},
			}

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Headers).To(expected)
		},
			Entry(
				"reduce by lineage",
				And(
					HaveKeyWithValue("U", []string{"lineage2"}),
					HaveKeyWithValue("V", []string{"lineage1"}),
					HaveKeyWithValue("W", []string{"lineage1"}),
				),
			),
			Entry(
				"narrowest child value",
				HaveKeyWithValue("S", []string{"endpoint"}),
			),
			Entry(
				"server overrides everything",
				HaveKeyWithValue("T", []string{"server"}),
			),
		)
	})

	Context("Query", func() {

		It("merges into the result", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("hello", "world", "in", "${var.s}"),
				},
				Lineage: []*model.Resource{
					{
						URITemplate: mustParseURITemplate("/{?x}"),
					},
				},
			}

			result, _ := model.NewRequest(
				resource,
				model.WithBaseURL("https://localhost:8080"),
				model.WithVars(map[string]any{"s": "to", "x": "y"}),
			)
			Expect(result.URL.String()).To(Equal("https://localhost:8080/?hello=world&in=to&x=y"))
		})

		DescribeTable("examples", func(expected types.GomegaMatcher) {
			resource := &model.ResolvedResource{
				Service: &model.Service{},
				Server: &model.Server{
					Query: newHeader("T", "server"),
				},
				Endpoint: &model.Endpoint{
					Query: newHeader("S", "endpoint", "E", "endpoint", "T", "X"),
				},
				Lineage: []*model.Resource{
					{
						Query: newHeader("S", "parent", "U", "lineage2", "W", "lineage2", "T", "X"),
					},
					{
						Query: newHeader("S", "child", "V", "lineage1", "W", "lineage1", "T", "X"),
					},
				},
			}

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.URL.Query()).To(expected)
		},
			Entry(
				"reduce by lineage",
				And(
					HaveKeyWithValue("U", []string{"lineage2"}),
					HaveKeyWithValue("V", []string{"lineage1"}),
					HaveKeyWithValue("W", []string{"lineage1"}),
				),
			),
			Entry(
				"narrowest child value",
				HaveKeyWithValue("S", []string{"endpoint"}),
			),
			Entry(
				"server overrides everything",
				HaveKeyWithValue("T", []string{"server"}),
			),
		)
	})

	newRequest := func(endpoint *model.Endpoint) *model.
		Request {
		GinkgoT().Setenv("CLIENT_SECRET", "s3cret")

		resource := &model.ResolvedResource{
			Service:  &model.Service{},
			Server:   &model.Server{Name: "dev"},
			Endpoint: endpoint,
		}
		req, err := model.NewRequest(resource)
		Expect(err).NotTo(HaveOccurred())
		return req
	}

	DescribeTable("ContentType",
		func(endpoint *model.Endpoint, expected string) {
			Expect(newRequest(endpoint).ContentType).To(Equal(expected))
		},
		Entry("form", &model.Endpoint{Form: newHeader("f", "v")}, "application/x-www-form-urlencoded"),
		Entry("JSON body", &model.Endpoint{Body: map[string]any{"a": "b"}}, "application/json"),
		Entry("JSON list body", &model.Endpoint{Body: []any{"a"}}, "application/json"),
		Entry("template body is unknown", &model.Endpoint{Body: "text"}, ""),
		Entry("raw body is unknown", &model.Endpoint{RawBody: "raw"}, ""),
		Entry("no body", &model.Endpoint{}, ""),
	)

	Context("context expander", func() {

		var exampleVarSet = &model.VarSet{
			Name: "@example/customers",
			Vars: map[string]map[string]any{
				"loyal": {"id": "ABC"},
			},
		}

		It("resolves a dotted path within the selected context varset", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("id", "${context.loyal.id}"),
				},
			}

			result, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
				model.WithContext(exampleVarSet),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.URL.Query()).To(HaveKeyWithValue("id", []string{"ABC"}))
		})

		It("resolves to nothing when there is no context", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("id", "${context.loyal.id}"),
				},
			}

			result, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.URL.Query()).To(HaveKeyWithValue("id", []string{""}))
		})
	})

	Context("var expander", func() {

		It("resolves a plain name from the effective vars", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("id", "${var.id}"),
				},
			}

			result, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
				model.WithVars(map[string]any{"id": "ABC"}),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.URL.Query()).To(HaveKeyWithValue("id", []string{"ABC"}))
		})

		It("resolves a qualified name by digging any varset in the model", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("id", "${var.@example/customers.loyal.id}"),
				},
			}

			mo := &model.Model{
				VarSets: []*model.VarSet{
					{
						Name: "@example/customers",
						Vars: map[string]map[string]any{
							"loyal": {"id": "ABC"},
						},
					},
				},
			}

			result, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
				model.WithModel(mo),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.URL.Query()).To(HaveKeyWithValue("id", []string{"ABC"}))
		})

		It("resolves to nothing for an unknown qualified varset", func() {
			resource := &model.ResolvedResource{
				Endpoint: &model.Endpoint{
					Query: newHeader("id", "${var.@unknown/varset.loyal.id}"),
				},
			}

			result, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
				model.WithModel(&model.Model{}),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.URL.Query()).To(HaveKeyWithValue("id", []string{""}))
		})
	})

	Context("Expansion of var values", func() {

		newRequest := func(vars map[string]any, endpoint *model.Endpoint, opts ...model.RequestOption) *model.Request {
			GinkgoT().Setenv("CLIENT_SECRET", "s3cret")

			resource := &model.ResolvedResource{
				Service:  &model.Service{},
				Server:   &model.Server{Name: "dev", Vars: vars},
				Endpoint: endpoint,
			}
			req, err := model.NewRequest(resource, append([]model.RequestOption{model.WithBaseURL("https://example.com")}, opts...)...)
			Expect(err).NotTo(HaveOccurred())
			return req
		}

		DescribeTable("query",
			func(vars map[string]any, expr string, expected string) {
				req := newRequest(vars, &model.Endpoint{Query: newHeader("q", expr)})
				Expect(req.URL.Query().Get("q")).To(Equal(expected))
			},
			Entry("var whose value refers to an env var",
				map[string]any{"secret": "${env.CLIENT_SECRET}"}, "${var.secret}", "s3cret"),
			Entry("unprefixed var whose value refers to an env var",
				map[string]any{"secret": "${env.CLIENT_SECRET}"}, "${secret}", "s3cret"),
			Entry("nested var whose value refers to an env var",
				map[string]any{"authForm": map[string]any{"clientSecret": "${env.CLIENT_SECRET}"}}, "${var.authForm.clientSecret}", "s3cret"),
			Entry("var whose value refers to another var",
				map[string]any{"a": "<${var.b}>", "b": "${env.CLIENT_SECRET}"}, "${var.a}", "<s3cret>"),
			Entry("var whose value interpolates",
				map[string]any{"a": "Bearer ${env.CLIENT_SECRET}"}, "${var.a}", "Bearer s3cret"),
		)

		It("expands the values of context vars", func() {
			req := newRequest(nil,
				&model.Endpoint{Query: newHeader("q", "${context.auth.secret}")},
				model.WithContext(&model.VarSet{
					Vars: map[string]map[string]any{"auth": {"secret": "${env.CLIENT_SECRET}"}},
				}),
			)
			Expect(req.URL.Query().Get("q")).To(Equal("s3cret"))
		})

		It("expands the values within a map var used in a JSON body", func() {
			req := newRequest(
				map[string]any{
					"authForm": map[string]any{
						"clientSecret": "${env.CLIENT_SECRET}",
						"scopes":       []any{"read", "${var.extraScope}"},
					},
					"extraScope": "write",
				},
				&model.Endpoint{Body: map[string]any{"auth": "${var.authForm}"}},
			)
			data, err := io.ReadAll(req.Body)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).To(MatchJSON(`{
				"auth": {"clientSecret": "s3cret", "scopes": ["read", "write"]}
			}`))
		})

		It("stops expanding a var which refers to itself", func() {
			req := newRequest(map[string]any{"a": "x${var.a}"}, &model.Endpoint{Query: newHeader("q", "${var.a}")})
			Expect(req.URL.Query().Get("q")).To(HavePrefix("xxxx"))
		})
	})

	Context("Expansion", func() {

		vars := map[string]any{
			"aMap": map[string]any{
				"anotherAttribute": "nested",
				"inner":            map[string]any{"k": "v"},
			},
			"a.b": "dotted",
		}

		varSet := &model.VarSet{
			Name: "@example/customers",
			Vars: map[string]map[string]any{
				"loyal": {"id": "ABC"},
			},
		}

		newRequest := func(endpoint *model.Endpoint) *model.Request {
			file := filepath.Join(GinkgoT().TempDir(), "token")
			Expect(os.WriteFile(file, []byte("s3cret"), 0600)).To(Succeed())

			resource := &model.ResolvedResource{
				Service:  &model.Service{},
				Endpoint: endpoint,
				Secrets: []*model.Secret{
					{Name: "token", Provider: &model.FileSecret{Path: file}},
				},
			}
			req, err := model.NewRequest(
				resource,
				model.WithBaseURL("https://example.com"),
				model.WithVars(vars),
				model.WithContext(varSet),
				model.WithModel(&model.Model{VarSets: []*model.VarSet{varSet}}),
			)
			Expect(err).NotTo(HaveOccurred())
			return req
		}

		readBody := func(req *model.Request) string {
			Expect(req.Body).NotTo(BeNil())
			data, err := io.ReadAll(req.Body)
			Expect(err).NotTo(HaveOccurred())
			return string(data)
		}

		DescribeTable("query",
			func(expr string, expected string) {
				req := newRequest(&model.Endpoint{Query: newHeader("q", expr)})
				Expect(req.URL.Query().Get("q")).To(Equal(expected))
			},
			Entry("var digs into maps", "${var.aMap.anotherAttribute}", "nested"),
			Entry("unprefixed var digs into maps", "${aMap.anotherAttribute}", "nested"),
			Entry("var key containing a dot", "${var.a.b}", "dotted"),
			Entry("unprefixed key containing a dot", "${a.b}", "dotted"),
			Entry("missing attribute", "${var.aMap.missing}", ""),
			Entry("qualified varset", "${var.@example/customers.loyal.id}", "ABC"),
			Entry("context", "${context.loyal.id}", "ABC"),
		)

		It("preserves map values when digging within a JSON body", func() {
			req := newRequest(&model.Endpoint{
				Body: map[string]any{
					"inner": "${var.aMap.inner}",
					"attr":  "${aMap.anotherAttribute}",
					"group": "${context.loyal}",
				},
			})
			Expect(readBody(req)).To(MatchJSON(`{
				"inner": {"k": "v"},
				"attr": "nested",
				"group": {"id": "ABC"}
			}`))
		})

		It("provides the same expansions to the body as to the rest of the request", func() {
			GinkgoT().Setenv("PASTICHE_TEST_ENV", "fromEnv")

			req := newRequest(&model.Endpoint{
				Body: map[string]any{
					"env":       "${env.PASTICHE_TEST_ENV}",
					"secret":    "${secret.token}",
					"context":   "${context.loyal.id}",
					"qualified": "${var.@example/customers.loyal.id}",
				},
			})
			Expect(readBody(req)).To(MatchJSON(`{
				"env": "fromEnv",
				"secret": "s3cret",
				"context": "ABC",
				"qualified": "ABC"
			}`))
		})

		It("digs into maps within a template body", func() {
			req := newRequest(&model.Endpoint{
				Body: `{{ var "var.aMap.anotherAttribute" }} {{ var "aMap.anotherAttribute" }}`,
			})
			Expect(readBody(req)).To(Equal("nested nested"))
		})

		It("digs into maps within a form body", func() {
			req := newRequest(&model.Endpoint{
				Form: newHeader("f", "${var.aMap.anotherAttribute}", "s", "${secret.token}"),
			})
			Expect(readBody(req)).To(Equal("f=nested&s=s3cret"))
		})
	})

	Context("Secrets", func() {

		var newResource = func(secrets []*model.Secret) *model.ResolvedResource {
			return &model.ResolvedResource{
				Service: &model.Service{},
				Secrets: secrets,
				Endpoint: &model.Endpoint{
					Headers: newHeader("Authorization", "Bearer ${secret.token}"),
				},
			}
		}

		It("expands file secrets and trims trailing whitespace by default", func() {
			file := filepath.Join(GinkgoT().TempDir(), "token")
			Expect(os.WriteFile(file, []byte("s3cret\n"), 0600)).To(Succeed())

			resource := newResource([]*model.Secret{
				{Name: "token", Provider: &model.FileSecret{Path: file}},
			})

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Headers).To(HaveKeyWithValue("Authorization", []string{"Bearer s3cret"}))
		})

		It("preserves trailing whitespace when requested", func() {
			file := filepath.Join(GinkgoT().TempDir(), "token")
			Expect(os.WriteFile(file, []byte("s3cret\n"), 0600)).To(Succeed())

			resource := newResource([]*model.Secret{
				{Name: "token", Provider: &model.FileSecret{Path: file, PreserveTrailingWhitespace: true}},
			})

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Headers).To(HaveKeyWithValue("Authorization", []string{"Bearer s3cret\n"}))
		})

		It("expands exec secrets from stdout", func() {
			resource := newResource([]*model.Secret{
				{Name: "token", Provider: &model.ExecSecret{Command: "printf s3cret"}},
			})

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Headers).To(HaveKeyWithValue("Authorization", []string{"Bearer s3cret"}))
		})

		It("returns a placeholder when the secret fails to load", func() {
			resource := newResource([]*model.Secret{
				{Name: "token", Provider: &model.FileSecret{Path: "/does/not/exist"}},
			})

			req, err := model.NewRequest(resource, model.WithBaseURL("https://example.com"))
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Headers).To(HaveKeyWithValue("Authorization", []string{"Bearer <missing secret token>"}))
		})
	})
})

func newHeader(namevalues ...string) model.Values {
	if len(namevalues)%2 != 0 {
		panic(fmt.Errorf("requires even number of arguments, got %d", len(namevalues)))
	}
	v := make(model.Values, 0, len(namevalues)/2)
	for kvp := range slices.Chunk(namevalues, 2) {
		v = append(v, model.Value{Name: kvp[0], Value: kvp[1]})
	}

	return v
}
