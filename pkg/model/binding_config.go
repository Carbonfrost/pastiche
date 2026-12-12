// Copyright 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model

import (
	"fmt"
	"strings"

	"github.com/Carbonfrost/pastiche/pkg/config"
)

func ToConfigFile(m *Model) *config.File {
	var services []config.Service
	for _, s := range m.Services {
		services = append(services, configService(s))
	}
	var varSets []config.VarSet
	for _, v := range m.VarSets {
		varSets = append(varSets, configVarSet(v))
	}
	var flows []config.Flow
	for _, f := range m.Flows {
		flows = append(flows, configFlow(f))
	}
	var mixins []config.Mixin
	for _, x := range m.Mixins {
		mixins = append(mixins, configMixin(x))
	}
	return &config.File{
		Schema:   config.SchemaFile,
		Services: services,
		VarSets:  varSets,
		Flows:    flows,
		Mixins:   mixins,
	}
}

// ToConfig converts a model value into the corresponding configuration value.
func ToConfig(v Item) any {
	switch value := v.(type) {
	case *Model:
		return ToConfigFile(value)
	case *Service:
		return configService(value)
	case *Server:
		return configServer(value)
	case *Resource:
		return configResource(value)
	case *Endpoint:
		return configEndpoint(value)
	case *VarSet:
		return configVarSet(value)
	case *Mixin:
		return configMixin(value)
	case *Flow:
		return configFlow(value)
	case *Step:
		return configStep(value)
	case Link:
		return configLink(value)
	case Client:
		return configClient(value)
	}
	panic(fmt.Errorf("unexpected type %T", v))
}

// Item is a value within the model.
type Item interface {
	itemSigil()
}

func (*Service) itemSigil()  {}
func (*Server) itemSigil()   {}
func (*Resource) itemSigil() {}
func (*Endpoint) itemSigil() {}
func (*VarSet) itemSigil()   {}
func (*Mixin) itemSigil()    {}
func (*Flow) itemSigil()     {}
func (*Step) itemSigil()     {}
func (Link) itemSigil()      {}
func (*Model) itemSigil()    {}

func configService(v *Service) config.Service {
	servers := make([]config.Server, len(v.Servers))
	for i, s := range v.Servers {
		servers[i] = configServer(s)
	}
	return config.Service{
		Schema:      config.SchemaService,
		Name:        v.Name,
		Comment:     v.Comment,
		Title:       v.Title,
		Description: v.Description,
		Tags:        v.Tags,
		Links:       configLinks(v.Links),
		Servers:     servers,
		Resources:   singleton(configResource(v.Resource)),
		Vars:        v.Vars,
		Client:      configClient(v.Client),
		Mixins:      configServiceMixins(v),
	}
}

func configServiceMixins(v *Service) []config.Mixin {
	var res []config.Mixin
	for _, m := range v.Mixins {
		res = append(res, configMixin(m))
	}
	for _, u := range v.UseMixins {
		res = append(res, config.Mixin{Use: u})
	}
	return res
}

func configMixinUses(uses []string) []config.MixinUse {
	if len(uses) == 0 {
		return nil
	}
	res := make([]config.MixinUse, len(uses))
	for i, u := range uses {
		res[i] = config.MixinUse{Use: u}
	}
	return res
}

func configServer(s *Server) config.Server {
	return config.Server{
		Schema:      config.SchemaServer,
		Name:        s.Name,
		Comment:     s.Comment,
		Title:       s.Title,
		Description: s.Description,
		Tags:        s.Tags,
		Links:       configLinks(s.Links),
		BaseURL:     s.BaseURL,
		Headers:     headerFromValues(s.Headers),
		Query:       headerFromValues(s.Query),
		Vars:        s.Vars,
		Mixins:      configMixinUses(s.UseMixins),
	}
}

func configResource(r *Resource) *config.Resource {
	uri := ""
	if r.URITemplate != nil {
		uri = r.URITemplate.String()
	}
	res := &config.Resource{
		Schema:      config.SchemaResource,
		Name:        r.Name,
		Comment:     r.Comment,
		Title:       r.Title,
		Description: r.Description,
		Tags:        r.Tags,
		Links:       configLinks(r.Links),
		URI:         uri,
		Headers:     headerFromValues(r.Headers),
		Query:       headerFromValues(r.Query),
		Body:        r.Body,
		RawBody:     r.RawBody,
		Vars:        r.Vars,
		Form:        headerFromValues(r.Form),
		Mixins:      configMixinUses(r.UseMixins),
	}

	for _, e := range r.Endpoints {
		ep := configEndpoint(e)

		switch strings.ToLower(e.Method) {
		case "get":
			res.Get = ep

		case "put":
			res.Put = ep

		case "post":
			res.Post = ep

		case "delete":
			res.Delete = ep

		case "options":
			res.Options = ep

		case "head":
			res.Head = ep

		case "trace":
			res.Trace = ep

		case "patch":
			res.Patch = ep

		default:
			panic("not implemented: custom endpoints")
		}
	}

	res.Resources = configResources(r.Resources)
	return res
}

func configResources(resources []*Resource) []config.Resource {
	res := make([]config.Resource, len(resources))
	for i, child := range resources {
		res[i] = *configResource(child)
	}
	return res
}

func configEndpoint(r *Endpoint) *config.Endpoint {
	return &config.Endpoint{
		Schema:      config.SchemaEndpoint,
		Name:        r.Name,
		Comment:     r.Comment,
		Title:       r.Title,
		Description: r.Description,
		Tags:        r.Tags,
		Links:       configLinks(r.Links),
		Headers:     headerFromValues(r.Headers),
		Query:       headerFromValues(r.Query),
		Body:        r.Body,
		RawBody:     r.RawBody,
		Vars:        r.Vars,
		Form:        headerFromValues(r.Form),
		Mixins:      configMixinUses(r.UseMixins),
	}
}

func configVarSet(v *VarSet) config.VarSet {
	return config.VarSet{
		Schema:      config.SchemaVarSet,
		Name:        v.Name,
		Comment:     v.Comment,
		Title:       v.Title,
		Description: v.Description,
		Tags:        v.Tags,
		Links:       configLinks(v.Links),
		Vars:        v.Vars,
	}
}

func configMixin(m *Mixin) config.Mixin {
	return config.Mixin{
		Schema:      config.SchemaMixin,
		Name:        m.Name,
		Comment:     m.Comment,
		Title:       m.Title,
		Description: m.Description,
		Tags:        m.Tags,
		Links:       configLinks(m.Links),
		Method:      m.Method,
		Headers:     headerFromValues(m.Headers),
		Query:       headerFromValues(m.Query),
		Form:        headerFromValues(m.Form),
		Body:        m.Body,
		RawBody:     m.RawBody,
		Vars:        m.Vars,
		Auth:        configAuth(m.Auth),
	}
}

func configFlow(f *Flow) config.Flow {
	return config.Flow{
		Schema:      config.SchemaFlow,
		Name:        f.Name,
		Comment:     f.Comment,
		Title:       f.Title,
		Description: f.Description,
		Tags:        f.Tags,
		Links:       configLinks(f.Links),
		Steps:       configSteps(f.Steps),
		Vars:        f.Vars,
	}
}

func configSteps(steps []*Step) []config.Step {
	res := make([]config.Step, len(steps))
	for i, s := range steps {
		res[i] = configStep(s)
	}
	return res
}

func configStep(s *Step) config.Step {
	step := config.Step{
		Name:        s.Name,
		Comment:     s.Comment,
		Title:       s.Title,
		Description: s.Description,
		Tags:        s.Tags,
		Links:       configLinks(s.Links),
		Method:      s.Method,
		Headers:     headerFromValues(s.Headers),
		Form:        headerFromValues(s.Form),
		Body:        s.Body,
		RawBody:     s.RawBody,
		Vars:        s.Vars,
	}

	switch t := s.Step.(type) {
	case *SpecStep:
		step.Spec = []string(t.Spec)
	case *URLStep:
		step.URL = t.URL
	}
	return step
}

func headerFromValues(v Values) config.Values {
	if v == nil {
		return nil
	}
	h := make(config.Values, len(v))
	for i, e := range v {
		h[i] = config.Value{
			Values:   e.Values,
			Name:     e.Name,
			Value:    e.Value,
			Optional: e.Optional,
			Merge:    config.MergeMode(e.Merge), // Allowed because these underlying values are the same
		}
	}
	return h
}

func configLinks(links []Link) []config.Link {
	res := make([]config.Link, len(links))
	for i, l := range links {
		res[i] = configLink(l)
	}
	return res
}

func configLink(l Link) config.Link {
	return config.Link{
		HRef:       l.HRef,
		HRefLang:   l.HRefLang,
		Audience:   l.Audience,
		Rel:        l.Rel,
		Title:      l.Title,
		IsTemplate: l.IsTemplate,
		Type:       l.Type,
	}
}

func configAuth(a Auth) *config.Auth {
	switch auth := a.(type) {
	case *BasicAuth:
		return &config.Auth{
			Basic: &config.BasicAuth{
				User:     auth.User,
				Password: auth.Password,
			},
		}
	}
	return nil
}

func configClient(c Client) *config.Client {
	if c == nil {
		return nil
	}
	switch client := c.(type) {
	case *HTTPClient:
		return &config.Client{
			HTTP: new(config.HTTPClient),
		}
	case *GRPCClient:
		return &config.Client{
			GRPC: &config.GRPCClient{
				DisableReflection: client.DisableReflection,
				ProtoSet:          client.ProtoSet,
				Plaintext:         client.Plaintext,
			},
		}
	case *WebSocketClient:
		return &config.Client{
			WebSocket: new(config.WebSocketClient),
		}
	}
	return nil
}

func singleton[T any](t *T) []T {
	if t == nil {
		return nil
	}
	return []T{*t}
}
