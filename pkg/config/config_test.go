// Copyright 2025, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
package config_test

import (
	"os"

	"github.com/Carbonfrost/pastiche/pkg/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"github.com/onsi/gomega/types"
)

var _ = Describe("Config", func() {

	Describe("LoadFile", func() {

		DescribeTable("examples",
			func(filename string, expected types.GomegaMatcher) {
				file, err := config.LoadFile(os.DirFS("testdata"), "valid-examples/"+filename)
				Expect(err).NotTo(HaveOccurred())

				Expect(file).To(expected)
			},

			Entry(
				"basic",
				"basic.yml",
				And(
					haveServers(ContainElement(
						config.Server{Name: "production", BaseURL: "https://example.sh/"},
					)),
					haveResources(ContainElement(
						config.Resource{Name: "r", URI: "/api/{name}.json"},
					)),
				),
			),
			Entry(
				"multi",
				"multi.yml",
				haveServices(ContainElements(
					config.Service{Name: "foo"},
					config.Service{Name: "bar"},
					config.Service{Name: "baz"},
				)),
			),
			Entry(
				"include",
				"include.yml",
				haveResources(ContainElements(
					MatchFields(IgnoreExtras,
						// TODO The Source attribute for the source of
						// the included document remains unchanged, so we do a fieldwise
						// comparison
						Fields{
							"Name": Equal("resource"),
							"URI":  Equal("/api/{name}.json"),
						}),
					MatchFields(IgnoreExtras,
						Fields{
							// This contains a relative path ./group/_a.resource.json
							"Name": Equal("a"),
							"URI":  Equal("/v2/{name}.json"),
						}),
				)),
			),
			Entry(
				"include finds relatives",
				"include_relatives.yml",
				haveServices(ContainElements(
					MatchFields(IgnoreExtras,
						Fields{
							"Name": Equal("b"),
							"Resources": ContainElements(
								MatchFields(IgnoreExtras,
									Fields{
										"Name": Equal("a"),
										"URI":  Equal("/v2/{name}.json"),
									}),
							),
						}),
				)),
			),
			Entry(
				"include cascades",
				"cascade.yml",
				haveResources(ConsistOf(
					MatchFields(IgnoreExtras,
						Fields{
							"Name":   Equal("a"),
							"URI":    Equal("/v2/{name}.json"),
							"Source": Equal("group/_cascade.resource.yml"),
						}),
				)),
			),
			Entry(
				"include services",
				"include_services.yml",
				haveServices(ContainElements(
					MatchFields(IgnoreExtras, Fields{"Name": Equal("basic")}),
					MatchFields(IgnoreExtras, Fields{"Name": Equal("t")}),
					MatchFields(IgnoreExtras, Fields{"Name": Equal("t_map")}),
				)),
			),
			Entry(
				"relative protoset",
				"relative_protoset.yml",
				haveService(
					PointTo(
						MatchFields(IgnoreExtras, Fields{"Client": Equal(&config.Client{
							GRPC: &config.GRPCClient{
								ProtoSet: "my.protoset",
							},
						})})),
				),
			),
			Entry(
				"preprocessed",
				"preprocessed.yml",
				haveService(
					PointTo(MatchFields(IgnoreExtras, Fields{"Servers": ConsistOf(config.Server{
						Name:  "s",
						Title: "t",
					})})),
				),
			),
			Entry(
				"output",
				"output.yml",
				haveResource(
					MatchFields(IgnoreExtras, Fields{"Output": ConsistOf(config.Output{
						Name:        "template",
						Title:       "Go Template",
						Description: "Description",
						Comment:     "Comment",
						Links: []config.Link{
							{Rel: "example", HRef: "https://example.com/go"},
						},
						IncludeMetadata: true,
						Template: &config.TemplateOutput{
							Text: "template body text",
						},
					},
						config.Output{
							Name: "relative template",
							Template: &config.TemplateOutput{
								File: "valid-examples/f.tpl",
							},
						},
						config.Output{
							Name: "absolute template",
							Template: &config.TemplateOutput{
								File: "/g.tpl",
							},
						})}),
				),
			),
			Entry(
				"secrets",
				"secrets.yml",
				And(
					haveService(
						PointTo(MatchFields(IgnoreExtras, Fields{"Secrets": ConsistOf(
							config.Secret{
								Name:        "token",
								Title:       "API Token",
								Description: "Description",
								Comment:     "Comment",
								Links: []config.Link{
									{Rel: "example", HRef: "https://example.com/go"},
								},
								Exec: &config.ExecSecret{
									Command: "op read op://vault/api/token",
								},
							},
							config.Secret{
								Name: "apiKey",
								File: &config.FileSecret{
									Path:                       "/etc/pastiche/api.key",
									PreserveTrailingWhitespace: true,
								},
							},
						)})),
					),
					haveServers(ContainElement(
						MatchFields(IgnoreExtras, Fields{"Secrets": ConsistOf(config.Secret{
							Name: "password",
							File: &config.FileSecret{
								Path: "/etc/pastiche/password",
							},
						})}),
					)),
				),
			),
			Entry(
				"vars",
				"vars.ymlvars",
				PointTo(MatchFields(IgnoreExtras, Fields{"VarSets": ConsistOf(config.VarSet{
					Name:        "@example/customers",
					Title:       "Customers",
					Description: "Description",
					Comment:     "Comment",
					Links: []config.Link{
						{Rel: "example", HRef: "https://example.com/go"},
					},
					Vars: map[string]map[string]any{
						"one": map[string]any{
							"id": float64(11),
						},
						"two": map[string]any{
							"id": float64(12),
						},
					},
				},
				)})),
			),
			Entry(
				"vars (JSON)",
				"vars.jsonvars",
				PointTo(MatchFields(IgnoreExtras, Fields{"VarSets": ConsistOf(config.VarSet{
					Name:        "@example/customers",
					Title:       "Customers",
					Description: "Description",
					Comment:     "Comment",
					Links: []config.Link{
						{Rel: "example", HRef: "https://example.com/go"},
					},
					Vars: map[string]map[string]any{
						"one": map[string]any{
							"id": float64(11),
						},
						"two": map[string]any{
							"id": float64(12),
						},
					},
				},
				)})),
			),
			Entry(
				"flows",
				"flows.yml",
				haveFlows(ContainElement(
					MatchFields(IgnoreExtras, Fields{
						"Name": Equal("@linear/gql.newBillRentIssue"),
						"Metadata": MatchFields(IgnoreExtras, Fields{
							"Title":       Equal("Linear Flow"),
							"Description": Equal("Example flow description"),
							"Comment":     Equal("Example flow comment"),
							"Links": ConsistOf(config.Link{
								Rel:  "documentation",
								HRef: "https://example.com/docs",
							}),
							"Tags": ConsistOf("example", "test"),
						}),
						"Steps": ConsistOf(
							MatchFields(IgnoreExtras, Fields{
								"Name": Equal("example spec-based step"),
								"Metadata": MatchFields(IgnoreExtras, Fields{
									"Title":       Equal("Spec Step"),
									"Description": Equal("A spec-based step"),
									"Comment":     Equal("Spec step comment"),
									"Tags":        ConsistOf("spec"),
								}),
								"Spec":   Equal(config.ServiceSpec{"@linear/gql", "issue"}),
								"Method": Equal("POST"),
							}),
							MatchFields(IgnoreExtras, Fields{
								"Name": Equal("example URL-based step"),
								"Metadata": MatchFields(IgnoreExtras, Fields{
									"Title":       Equal("URL Step"),
									"Description": Equal("A URL-based step"),
									"Comment":     Equal("URL step comment"),
									"Tags":        ConsistOf("url"),
								}),
								"URL":    Equal("https://go.example.com/"),
								"Method": Equal("GET"),
							}),
						),
					}),
				)),
			),
			Entry(
				"mixins",
				"mixins.yml",
				haveMixins(ContainElements(
					MatchFields(IgnoreExtras, Fields{
						"Name": Equal("staging"),
						"Metadata": MatchFields(IgnoreExtras, Fields{
							"Title":       Equal("Staging"),
							"Description": Equal("Example mixin description"),
							"Comment":     Equal("Example mixin comment"),
							"Tags":        ConsistOf("example", "test"),
							"Links": ConsistOf(config.Link{
								Rel:  "documentation",
								HRef: "https://example.com/docs",
							}),
						}),
						"Method":  Equal("POST"),
						"Headers": Equal(config.ValuesFromMap(map[string][]string{"X-Environment": {"staging"}})),
						"Query":   Equal(config.ValuesFromMap(map[string][]string{"trace": {"1"}})),
						"Form":    Equal(config.ValuesFromMap(map[string][]string{"grant_type": {"client_credentials"}})),
						"Body":    Equal(`{"from":"mixin"}`),
						"Vars":    Equal(map[string]any{"tenant": "acme"}),
						"Auth": Equal(&config.Auth{
							Basic: &config.BasicAuth{User: "u", Password: "p"},
						}),
					}),
					// The definition of this mixin is sourced from another file
					MatchFields(IgnoreExtras, Fields{
						"Name":  Equal("verbose"),
						"Query": Equal(config.ValuesFromMap(map[string][]string{"verbose": {"true"}})),
					}),
				)),
			),
			Entry(
				"mixin use",
				"mixin_use.yml",
				haveServices(ContainElement(MatchFields(IgnoreExtras, Fields{
					"Name": Equal("@example/orders"),
					"Mixins": ConsistOf(
						MatchFields(IgnoreExtras, Fields{"Name": Equal("local")}),
						config.Mixin{Use: "local"},
					),
					"Servers": ConsistOf(MatchFields(IgnoreExtras, Fields{
						"Mixins": ConsistOf(config.MixinUse{Use: "@example/gateway.auth"}),
					})),
					"Resources": ConsistOf(MatchFields(IgnoreExtras, Fields{
						"Mixins": ConsistOf(config.MixinUse{Use: "@example/gateway.auth"}),
						"Get": PointTo(MatchFields(IgnoreExtras, Fields{
							"Mixins": ConsistOf(config.MixinUse{Use: "verbose"}),
						})),
					})),
				}))),
			),
			Entry(
				"query",
				"query.yml",
				haveResources(ContainElement(
					config.Resource{
						Name: "r",
						Query: config.ValuesFromMap(map[string][]string{
							"p": []string{"a"},
							"q": []string{"a", "r"},
						}),
					},
				)),
			),
		)

		DescribeTable("errors",
			func(filename string, expected types.GomegaMatcher) {
				_, err := config.LoadFile(os.DirFS("testdata/err-examples"), filename)
				Expect(err).To(expected)
			},

			Entry(
				"unsupported file extension",
				"error_unsupported.html",
				MatchError(config.ErrUnsupportedFileFormat),
			),
			Entry(
				"both service and service list",
				"error_serviceList.yml",
				MatchError("must contain either service definition or services list, but not both"),
			),
			Entry(
				"missing included file",
				"error_includeNotFound.yml",
				MatchError(
					Or(
						ContainSubstring("no such file or directory"),
						ContainSubstring("cannot find the file specified"),
					)),
			),
			Entry(
				"cyclic include",
				"error_includeCycle.yml",
				MatchError(config.ErrIncludeDepthExceeded),
			),
			Entry(
				"unknown attributes",
				"unknown-attributes.yml",
				MatchError(ContainSubstring(`unknown object member name "unknownAttribute"`)),
			),
			Entry(
				"mixin use combined with a definition",
				"error_mixinUseAndDefinition.yml",
				MatchError(ContainSubstring(`mixin "@example/gateway.auth": use cannot be combined with the definition of a mixin`)),
			),
			Entry(
				"mixin use outside of a service",
				"error_mixinUseOutsideService.yml",
				MatchError(ContainSubstring(`mixin "@example/gateway.auth": use is allowed only within a service, server, resource, or endpoint`)),
			),
			Entry(
				"mixin definition within a resource",
				"error_mixinDefinitionInResource.yml",
				MatchError(ContainSubstring(`unknown object member name "headers" within "/resources/0/mixins/0"`)),
			),
			Entry(
				"included file with unknown attributes",
				"include-unknown-attributes.yml",
				MatchError(MatchRegexp(`unknown-attributes.yml: .+ unknown object member name "unknownAttribute"`)),
			),
		)

	})

})

func haveService(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Service
	}, m)
}

func haveServices(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Services
	}, m)
}

func haveServers(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Service.Servers
	}, m)
}

func haveResources(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Service.Resources
	}, m)
}

func haveResource(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Service.Resources[0]
	}, m)
}

func haveMixins(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Mixins
	}, m)
}

func haveFlows(m OmegaMatcher) OmegaMatcher {
	return WithTransform(func(cfg any) any {
		return cfg.(*config.File).Flows
	}, m)
}
