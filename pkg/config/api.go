// Copyright 2025, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package config

import (
	"encoding/json"
	"strings"
)

type File struct {
	Schema string `json:"$schema,omitempty"`

	*Service

	Services []Service `json:"services,omitempty"`
	VarSets  []VarSet  `json:"varSets,omitempty"`
	Flows    []Flow    `json:"flows,omitempty"`
	Mixins   []Mixin   `json:"mixins,omitempty"`

	name string
}

type Metadata struct {
	Comment     string   `json:"comment,omitempty"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Links       []Link   `json:"links,omitempty"`
}

type Service struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`

	Metadata
	Servers   []Server       `json:"servers,omitempty"`
	Resources []Resource     `json:"resources,omitempty"`
	Vars      map[string]any `json:"vars,omitempty"`
	Client    *Client        `json:"client,omitempty"`
	Auth      *Auth          `json:"auth,omitempty"`
	Output    []Output       `json:"output,omitempty"`
	Secrets   []Secret       `json:"secrets,omitempty"`
	VarSets   []VarSet       `json:"varSets,omitempty"`
	Params    []Param        `json:"params,omitempty"`

	// Mixins contains both the definitions of mixins which are scoped to the
	// service and the mixins which the service uses (entries with use).
	Mixins []Mixin `json:"mixins,omitempty"`
}

type Header = Values
type Form = Values

type Server struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`

	Metadata
	BaseURL string         `json:"baseUrl"`
	Headers Header         `json:"headers,omitempty"`
	Query   Header         `json:"query,omitempty"`
	Vars    map[string]any `json:"vars,omitempty"`
	Auth    *Auth          `json:"auth,omitempty"`
	Output  []Output       `json:"output,omitempty"`
	Secrets []Secret       `json:"secrets,omitempty"`
	VarSets []VarSet       `json:"varSets,omitempty"`
	Params  []Param        `json:"params,omitempty"`
	Mixins  []MixinUse     `json:"mixins,omitempty"`
}

type Resource struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`

	Metadata
	Resources []Resource     `json:"resources,omitempty"`
	URI       string         `json:"uri,omitempty"`
	Headers   Header         `json:"headers,omitempty"`
	Query     Header         `json:"query,omitempty"`
	Form      Form           `json:"form,omitempty"`
	Get       *Endpoint      `json:"get,omitempty"`
	Put       *Endpoint      `json:"put,omitempty"`
	Post      *Endpoint      `json:"post,omitempty"`
	Delete    *Endpoint      `json:"delete,omitempty"`
	Options   *Endpoint      `json:"options,omitempty"`
	Head      *Endpoint      `json:"head,omitempty"`
	Trace     *Endpoint      `json:"trace,omitempty"`
	Patch     *Endpoint      `json:"patch,omitempty"`
	Body      any            `json:"body,omitempty"`
	RawBody   any            `json:"rawBody,omitempty"`
	Vars      map[string]any `json:"vars,omitempty"`
	Auth      *Auth          `json:"auth,omitempty"`
	Output    []Output       `json:"output,omitempty"`
	Params    []Param        `json:"params,omitempty"`
	Mixins    []MixinUse     `json:"mixins,omitempty"`
}

type VarSet struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`

	Metadata
	Vars map[string]map[string]any `json:"vars,omitempty"`
}

// Mixin either defines a mixin or, when Use is set, refers to a mixin
// defined elsewhere so that it is applied within the enclosing context.
type Mixin struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`
	Use    string `json:"use,omitempty"`

	Metadata
	Method  string         `json:"method,omitempty"`
	Headers Header         `json:"headers,omitempty"`
	Query   Header         `json:"query,omitempty"`
	Form    Form           `json:"form,omitempty"`
	Body    any            `json:"body,omitempty"`
	RawBody any            `json:"rawBody,omitempty"`
	Vars    map[string]any `json:"vars,omitempty"`
	Auth    *Auth          `json:"auth,omitempty"`
}

// MixinUse refers to a mixin, which is applied within the enclosing context.
// The name is either the name of a mixin defined by the same service or at
// the top level, or a qualified name such as @example/gateway.auth, which
// names the mixin auth defined by the service @example/gateway.
type MixinUse struct {
	Use string `json:"use"`
}

type Client struct {
	HTTP      *HTTPClient      `json:"http,omitempty"`
	GRPC      *GRPCClient      `json:"grpc,omitempty"`
	WebSocket *WebSocketClient `json:"ws,omitempty"`
}

type HTTPClient struct {
}

type GRPCClient struct {
	DisableReflection bool   `json:"disableReflection,omitzero"`
	ProtoSet          string `json:"protoset,omitempty"`
	Plaintext         bool   `json:"plaintext,omitzero"`
}

type WebSocketClient struct {
}

type Auth struct {
	Basic *BasicAuth `json:"basic,omitempty"`
}

type BasicAuth struct {
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

type Output struct {
	Name string `json:"name,omitempty"`

	Metadata
	IncludeMetadata bool            `json:"includeMetadata,omitzero"`
	Template        *TemplateOutput `json:"template,omitempty"`
	JMESPath        *JMESPathOutput `json:"jmespath,omitempty"`
	XPath           *XPathOutput    `json:"xpath,omitempty"`
	Dig             *DigOutput      `json:"dig,omitempty"`
	JSON            *JSONOutput     `json:"json,omitempty"`
	XML             *XMLOutput      `json:"xml,omitempty"`
	YAML            *YAMLOutput     `json:"yaml,omitempty"`
}

type Secret struct {
	Name string `json:"name,omitempty"`

	Metadata
	Exec *ExecSecret `json:"exec,omitempty"`
	File *FileSecret `json:"file,omitempty"`
}

type ExecSecret struct {
	Command string `json:"command,omitempty"`
}

type FileSecret struct {
	Path                       string `json:"path,omitempty"`
	PreserveTrailingWhitespace bool   `json:"preserveTrailingWhitespace,omitzero"`
}

type TemplateOutput struct {
	Text string `json:"text,omitempty"`
	File string `json:"file,omitempty"`
}

type JMESPathOutput struct {
	Query string `json:"query,omitempty"`
}

type XPathOutput struct {
	Query string `json:"query,omitempty"`
}

type DigOutput struct {
	Query string `json:"query,omitempty"`
}

type JSONOutput struct {
	Pretty bool `json:"pretty,omitempty"`
}

type XMLOutput struct {
	Pretty bool `json:"pretty,omitempty"`
}

type YAMLOutput struct {
}

type Endpoint struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`

	Metadata
	Headers Header         `json:"headers,omitempty"`
	Query   Header         `json:"query,omitempty"`
	Form    Form           `json:"form,omitempty"`
	Body    any            `json:"body,omitempty"`
	RawBody any            `json:"rawBody,omitempty"`
	Vars    map[string]any `json:"vars,omitempty"`
	Auth    *Auth          `json:"auth,omitempty"`
	Output  []Output       `json:"output,omitempty"`
	Params  []Param        `json:"params,omitempty"`
	Mixins  []MixinUse     `json:"mixins,omitempty"`
}

type Link struct {
	HRef       string `json:"href,omitempty"`
	HRefLang   string `json:"hrefLang,omitempty"`
	Audience   string `json:"audience,omitempty"`
	Rel        string `json:"rel,omitempty"`
	Title      string `json:"title,omitempty"`
	Type       string `json:"type,omitempty"`
	IsTemplate bool   `json:"isTemplate,omitempty"`
}

type Flow struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`

	Metadata
	Steps []Step         `json:"steps,omitempty"`
	Vars  map[string]any `json:"vars,omitempty"`
}

type Step struct {
	Name string `json:"name,omitempty"`

	Metadata
	Method  string         `json:"method,omitempty"`
	Headers Header         `json:"headers,omitempty"`
	Form    Form           `json:"form,omitempty"`
	Body    any            `json:"body,omitempty"`
	RawBody any            `json:"rawBody,omitempty"`
	Vars    map[string]any `json:"vars,omitempty"`
	Spec    ServiceSpec    `json:"spec,omitempty"`
	URL     string         `json:"url,omitempty"`
}

type ServiceSpec []string

func (s *ServiceSpec) UnmarshalJSON(data []byte) error {
	var path string
	if err := json.Unmarshal(data, &path); err == nil {
		*s = strings.Split(path, ".")
		return nil
	}

	var slice []string
	if err := json.Unmarshal(data, &slice); err != nil {
		return err
	}
	*s = slice
	return nil
}

type Param struct {
	Name string `json:"name"`
	Metadata

	Default any `json:"default,omitempty"`
}

func (f *File) Name() string {
	return f.name
}

func (f *File) SetName(name string) {
	f.name = name
}

func (*File) fileOrModuleSigil() {}

var _ FileOrModule = (*File)(nil)
