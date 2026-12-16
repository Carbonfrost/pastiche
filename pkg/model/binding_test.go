// Copyright 2023, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Carbonfrost/joe-cli-http/uritemplates"
	"github.com/Carbonfrost/pastiche/pkg/config"
	"github.com/Carbonfrost/pastiche/pkg/model"
	. "github.com/onsi/gomega/gstruct"
	"github.com/onsi/gomega/types"
)

type resolveResultMatches struct {
	Service, Resource types.GomegaMatcher
}

var _ = Describe("Resolve", func() {

	DescribeTable("examples", func(spec []string, match resolveResultMatches) {
		subject := model.New(&config.File{
			Services: []config.Service{
				config.ExampleHTTPBinorg(),
			},
		})

		merged, err := subject.Resolve(spec, "", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(merged.Service).To(match.Service)
		Expect(merged.Resource).To(match.Resource)
	},
		Entry("simple",
			[]string{"httpbin", "get"},
			resolveResultMatches{
				Service:  PointTo(MatchFields(IgnoreExtras, Fields{"Name": Equal("httpbin")})),
				Resource: PointTo(MatchFields(IgnoreExtras, Fields{"Name": Equal("get")})),
			},
		),
		Entry("nested resource",
			[]string{"httpbin", "status", "codes"},
			resolveResultMatches{
				Service:  PointTo(MatchFields(IgnoreExtras, Fields{"Name": Equal("httpbin")})),
				Resource: PointTo(MatchFields(IgnoreExtras, Fields{"Name": Equal("codes")})),
			},
		),
	)

	Describe("Links", func() {

		Describe("Href", func() {

			It("resolves href variables", func() {
				m := model.New(&config.File{
					Services: []config.Service{
						{
							Name: "a",
							Links: []config.Link{
								{
									IsTemplate: true,
									HRef:       "/{var}",
								},
							},
							Servers: []config.Server{
								{Name: "default"},
							},
						},
					},
				})
				rr, _ := m.Resolve(strings.Fields("a"), "default", "")
				baseURL := "https://example.com"
				merged, _ := model.NewRequest(rr, model.WithBaseURL(baseURL), model.WithVars(map[string]any{"var": "hello"}))

				Expect(merged.Links[0].HRef).To(Equal("https://example.com/hello"))
			})

		})
	})

	Describe("Params", func() {

		It("aggregates params by unique names across hierarchy", func() {
			m := model.New(&config.File{
				Services: []config.Service{
					{
						Name: "a",
						Params: []config.Param{
							{Name: "serviceParam", Title: "Service Param"},
						},
						Servers: []config.Server{
							{
								Name: "default",
								Params: []config.Param{
									{Name: "serverParam", Title: "Server Param"},
								},
							},
						},
						Resources: []config.Resource{
							{
								Name: "b",
								Params: []config.Param{
									{Name: "resourceParam", Title: "Resource Param"},
								},
								Resources: []config.Resource{
									{
										Name: "c",
										Params: []config.Param{
											{Name: "nestedResourceParam", Title: "Nested Resource Param"},
										},
										Get: &config.Endpoint{
											Params: []config.Param{
												{Name: "endpointParam", Title: "Endpoint Param"},
											},
										},
									},
								},
							},
						},
					},
				},
			})

			rr, _ := m.Resolve(strings.Fields("a b c"), "default", "")
			params := rr.Params

			Expect(params).To(HaveLen(5))
			Expect(params[0].Name).To(Equal("serviceParam"))
			Expect(params[1].Name).To(Equal("resourceParam"))
			Expect(params[2].Name).To(Equal("nestedResourceParam"))
			Expect(params[3].Name).To(Equal("endpointParam"))
			Expect(params[4].Name).To(Equal("serverParam"))
		})

		It("does not merge metadata for duplicate param names", func() {
			m := model.New(&config.File{
				Services: []config.Service{
					{
						Name: "a",
						Params: []config.Param{
							{Name: "duplicateParam", Title: "Service Level", Description: "Service desc"},
						},
						Servers: []config.Server{
							{Name: "default"},
						},
						Resources: []config.Resource{
							{
								Name: "b",
								Params: []config.Param{
									{Name: "duplicateParam", Title: "Resource Level", Description: "Resource desc"},
								},
								Get: &config.Endpoint{
									Params: []config.Param{
										{Name: "duplicateParam", Title: "Endpoint Level", Description: "Endpoint desc"},
									},
								},
							},
						},
					},
				},
			})

			rr, _ := m.Resolve(strings.Fields("a b"), "default", "")
			params := rr.Params

			Expect(params).To(HaveLen(1))
			Expect(params[0].Name).To(Equal("duplicateParam"))
			Expect(params[0].Title).To(Equal("Service Level"))
			Expect(params[0].Description).To(Equal("Service desc"))
		})

		Context("defaults", func() {
			var rr *model.ResolvedResource

			BeforeEach(func() {
				m := model.New(&config.File{
					Services: []config.Service{
						{
							Name: "@go/pkg",
							Servers: []config.Server{
								{Name: "default", BaseURL: "https://example.com"},
							},
							Vars: map[string]any{"fromVars": "vars"},
							Params: []config.Param{
								{Name: "fromVars", Default: "ignored"},
							},
							Resources: []config.Resource{
								{
									Name: "pkg",
									URI:  "/v1/package/{path}{?module,fromVars}",
									Params: []config.Param{
										{Name: "module", Default: "golang.org/x/time/rate"},
										{Name: "path"},
									},
									Get: &config.Endpoint{
										Query: config.ValuesFromMap(map[string][]string{"q": {"${module}"}}),
										Params: []config.Param{
											{Name: "module", Default: "endpoint/wins"},
										},
									},
								},
							},
						},
					},
				})

				var err error
				rr, err = m.Resolve(strings.Fields("@go/pkg pkg"), "default", "")
				Expect(err).NotTo(HaveOccurred())
			})

			It("converts the default from configuration", func() {
				Expect(rr.Params).To(ContainElement(HaveField("Default", "golang.org/x/time/rate")))
			})

			It("uses the default for template expansion and the expander", func() {
				req, err := model.NewRequest(rr, model.WithVars(map[string]any{"path": "p"}))
				Expect(err).NotTo(HaveOccurred())
				Expect(req.URL.Path).To(Equal("/v1/package/p"))
				Expect(req.URL.Query()).To(HaveKeyWithValue("module", []string{"endpoint/wins"}))
				Expect(req.URL.Query()).To(HaveKeyWithValue("q", []string{"endpoint/wins"}))
			})

			It("prefers explicit vars over defaults", func() {
				req, err := model.NewRequest(rr, model.WithVars(map[string]any{"path": "p", "module": "x/y"}))
				Expect(err).NotTo(HaveOccurred())
				Expect(req.URL.Query()).To(HaveKeyWithValue("module", []string{"x/y"}))
			})

			It("prefers vars defined in configuration over defaults", func() {
				req, err := model.NewRequest(rr, model.WithVars(map[string]any{"path": "p"}))
				Expect(err).NotTo(HaveOccurred())
				Expect(req.Vars).To(HaveKeyWithValue("fromVars", "vars"))
			})
		})
	})

	Describe("Auth", func() {

		DescribeTable("examples", func(spec string, m *model.Model) {
			rr, _ := m.Resolve(strings.Fields(spec), "default", "")
			merged, _ := model.NewRequest(rr)
			Expect(merged.Auth).To(Equal(&model.BasicAuth{User: "expected"}))
		},
			Entry("from endpoint", "a b", model.New(&config.File{
				Services: []config.Service{
					{
						Name: "a",
						Servers: []config.Server{
							{Name: "default"},
						},
						Resources: []config.Resource{
							{
								Name: "b",
								Get: &config.Endpoint{
									Auth: &config.Auth{
										Basic: &config.BasicAuth{
											User: "expected",
										},
									},
								},
							},
						},
					},
				},
			})),
			Entry("from resource", "a b", model.New(&config.File{
				Services: []config.Service{
					{
						Name: "a",
						Servers: []config.Server{
							{Name: "default"},
						},
						Resources: []config.Resource{
							{
								Name: "b",
								Auth: &config.Auth{
									Basic: &config.BasicAuth{
										User: "expected",
									},
								},
							},
						},
					},
				},
			})),
			Entry("from nested resource", "a b c", model.New(&config.File{
				Services: []config.Service{
					{
						Name: "a",
						Servers: []config.Server{
							{Name: "default"},
						},
						Resources: []config.Resource{
							{
								Name: "b",
								Auth: &config.Auth{
									Basic: &config.BasicAuth{
										User: "should be overridden by descendant",
									},
								},
								Resources: []config.Resource{
									{
										Name: "c",
										Auth: &config.Auth{
											Basic: &config.BasicAuth{
												User: "expected",
											},
										},
									},
								},
							},
						},
					},
				},
			})),
		)
	})
})

var _ = Describe("Header", func() {

	DescribeTable("examples", func(expected types.GomegaMatcher) {
		subject := model.New(&config.File{
			Services: []config.Service{
				{
					Name: "a",
					Servers: []config.Server{
						{
							Name:    "default",
							Headers: config.ValuesFromMap(map[string][]string{"X-From-Server": []string{"server"}}),
						},
					},
					Resources: []config.Resource{
						{
							Name:    "b",
							Headers: config.ValuesFromMap(map[string][]string{"X-Nested": []string{"b"}}),
							Resources: []config.Resource{
								{
									Name:    "c",
									Headers: config.ValuesFromMap(map[string][]string{"X-From-Resource": []string{"resource"}}),
									Get: &config.Endpoint{
										Headers: config.ValuesFromMap(map[string][]string{"X-From-Endpoint": []string{"endpoint"}}),
									},
								},
							},
						},
					},
				},
			},
		})

		spec := []string{"a", "b", "c"}
		rr, _ := subject.Resolve(spec, "default", "")
		merged, _ := model.NewRequest(rr)
		Expect(merged.Headers).To(expected)
	},
		Entry("copied from resource", HaveKeyWithValue("X-From-Resource", []string{"resource"})),
		Entry("copied from endpoint", HaveKeyWithValue("X-From-Endpoint", []string{"endpoint"})),
		Entry("copied from server", HaveKeyWithValue("X-From-Server", []string{"server"})),
		Entry("copied from nested", HaveKeyWithValue("X-Nested", []string{"b"})),
	)

	It("expands variables", func() {
		subject := model.New(&config.File{
			Services: []config.Service{
				{
					Name: "a",
					Servers: []config.Server{
						{
							Name: "default",
							Headers: config.ValuesFromMap(map[string][]string{
								"Test": []string{"${var}"},
								"S":    []string{"${varServer}"},
								"R":    []string{"${varResource}"},
							}),
							Vars: map[string]any{
								"varServer": "endpoint value from S var set",
							},
						},
					},
					Resources: []config.Resource{
						{
							Name: "b",
							Vars: map[string]any{
								"varResource": "endpoint value from R var set",
							},
						},
					},
				},
			},
		})

		spec := []string{"a", "b"}

		rr, _ := subject.Resolve(spec, "default", "")
		merged, _ := model.NewRequest(rr, model.WithVars(uritemplates.Vars{
			"var": "endpoint value from var",
		}))
		Expect(merged.Headers).To(HaveKeyWithValue("Test", []string{"endpoint value from var"}))
		Expect(merged.Headers).To(HaveKeyWithValue("S", []string{"endpoint value from S var set"}))
		Expect(merged.Headers).To(HaveKeyWithValue("R", []string{"endpoint value from R var set"}))
	})
})

var _ = Describe("ResolvedReference", func() {

	Describe("URL", func() {

		DescribeTable("examples", func(spec []string, vars map[string]any, expected string) {
			subject := model.New(&config.File{
				Services: []config.Service{
					config.ExampleHTTPBinorg(),
					{
						Name: "a",
						Servers: []config.Server{
							{
								Vars: map[string]any{
									"baseURL": "http://server.example",
								},
							},
						},
						Resources: []config.Resource{
							{
								Name: "get",
								URI:  "{+baseURL}/get",
							},
						},
					},
					{
						Name: "b",
						Servers: []config.Server{
							{
								BaseURL: "{+baseURL}",
								Vars: map[string]any{
									"baseURL": "http://var.example:8080",
								},
							},
						},
						Resources: []config.Resource{
							{
								Name: "make",
								URI:  "make",
							},
						},
					},
				},
			})

			rr, err := subject.Resolve(spec, "", "")
			Expect(err).NotTo(HaveOccurred())

			merged, _ := model.NewRequest(rr, model.WithVars(vars))
			url := merged.URL
			Expect(url.String()).To(Equal(expected))
		},
			Entry("simple",
				[]string{"httpbin", "get"},
				nil,
				"https://httpbin.org/get",
			),
			Entry("nested resource",
				[]string{"httpbin", "status", "codes"},
				map[string]any{"codes": 200},
				"https://httpbin.org/status/200",
			),
			Entry("using vars",
				[]string{"a", "get"},
				nil,
				"http://server.example/get",
			),
			Entry("baseURL also using vars",
				[]string{"b", "make"},
				nil,
				"http://var.example:8080/make",
			),
		)

	})
})

var _ = Describe("New", func() {

	DescribeTable("resource binding", func(r config.Resource, match types.GomegaMatcher) {
		subject := model.New(&config.File{
			Services: []config.Service{
				{
					Name:      "s",
					Resources: []config.Resource{r},
				},
			},
		})

		s, _ := subject.Service("s")
		Expect(s.Resource.Resources[0]).To(match)
	},
		Entry("assume GET when no endpoint is defined",
			config.Resource{
				Name: "",
			},
			PointTo(MatchFields(IgnoreExtras,
				Fields{
					"Endpoints": MatchElementsWithIndex(IndexIdentity, IgnoreExtras,
						Elements{
							"0": PointTo(MatchFields(IgnoreExtras, Fields{"Method": Equal("GET")})),
						}),
				})),
		),
	)
})

var _ = Describe("Secrets", func() {

	var resolve = func(svc config.Service) *model.ResolvedResource {
		subject := model.New(&config.File{Services: []config.Service{svc}})
		rr, err := subject.Resolve(strings.Fields("s"), "default", "")
		Expect(err).NotTo(HaveOccurred())
		return rr
	}

	It("discriminates secret sources by type", func() {
		rr := resolve(config.Service{
			Name:    "s",
			Servers: []config.Server{{Name: "default"}},
			Secrets: []config.Secret{
				{Name: "token", Exec: &config.ExecSecret{Command: "echo hi"}},
				{Name: "key", File: &config.FileSecret{Path: "/k", PreserveTrailingWhitespace: true}},
			},
		})

		Expect(rr.Secrets).To(ConsistOf(
			PointTo(MatchFields(IgnoreExtras, Fields{
				"Name":     Equal("token"),
				"Provider": Equal(&model.ExecSecret{Command: "echo hi"}),
			})),
			PointTo(MatchFields(IgnoreExtras, Fields{
				"Name":     Equal("key"),
				"Provider": Equal(&model.FileSecret{Path: "/k", PreserveTrailingWhitespace: true}),
			})),
		))
	})

	It("combines service and server secrets, server overriding by name", func() {
		rr := resolve(config.Service{
			Name: "s",
			Secrets: []config.Secret{
				{Name: "token", File: &config.FileSecret{Path: "/service"}},
				{Name: "shared", File: &config.FileSecret{Path: "/service"}},
			},
			Servers: []config.Server{
				{
					Name: "default",
					Secrets: []config.Secret{
						{Name: "shared", File: &config.FileSecret{Path: "/server"}},
					},
				},
			},
		})

		Expect(rr.Secrets).To(ConsistOf(
			PointTo(MatchFields(IgnoreExtras, Fields{"Name": Equal("token")})),
			PointTo(MatchFields(IgnoreExtras, Fields{
				"Name":     Equal("shared"),
				"Provider": Equal(&model.FileSecret{Path: "/server"}),
			})),
		))
	})
})
