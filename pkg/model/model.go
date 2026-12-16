// Copyright 2025, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Carbonfrost/joe-cli-http/httpclient"
	"github.com/Carbonfrost/joe-cli-http/uritemplates"
	"github.com/Carbonfrost/pastiche/pkg/config"
	"github.com/Carbonfrost/pastiche/pkg/internal/log"
)

type Model struct {
	Services []*Service
	VarSets  []*VarSet
	Flows    []*Flow
	Mixins   []*Mixin

	cacheByName        map[string]*Service
	cacheVarSetsByName map[string]*VarSet
	cacheMixinsByName  map[string]*Mixin
}

type Service struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Servers     []*Server
	Links       []Link
	Resource    *Resource
	Vars        map[string]any
	Params      []*Param
	Client      Client
	Auth        Auth
	Output      []*Output
	Secrets     []*Secret

	// Mixins are the mixins which the service defines, which are named
	// using the service name as a qualifier, as in @example/gateway.auth
	Mixins []*Mixin

	// UseMixins are the names of the mixins which the service uses
	UseMixins []string
}

type Server struct {
	Name        string
	Comment     string
	Description string
	Tags        []string
	Title       string
	BaseURL     string
	Headers     Values
	Query       Values
	Form        Values
	Links       []Link
	Vars        map[string]any
	Params      []*Param
	Auth        Auth
	Output      []*Output
	Secrets     []*Secret
	UseMixins   []string
}

type Resource struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Resources   []*Resource
	Endpoints   []*Endpoint
	URITemplate *uritemplates.URITemplate
	Headers     Values
	Query       Values
	Form        Values
	Links       []Link
	Command     []string
	Body        any
	RawBody     any
	Vars        map[string]any
	Params      []*Param
	Auth        Auth
	Output      []*Output
	UseMixins   []string
}

type Endpoint struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Method      string
	Headers     Values
	Query       Values
	Form        Values
	Links       []Link
	Body        any
	RawBody     any
	Vars        map[string]any
	Params      []*Param
	Auth        Auth
	Output      []*Output
	UseMixins   []string
}

type Link struct {
	HRef       string
	HRefLang   string
	Audience   string
	Rel        string
	Title      string
	Type       string
	IsTemplate bool
}

type VarSet struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Links       []Link
	Vars        map[string]map[string]any
}

// Resolve looks up the value used to fill the variable named target, at the
// given dotted path within the varset. The first path segment names a group
// within Vars. When the path names only the group, the property within that
// group whose name matches target is used instead.
func (v *VarSet) Resolve(target, path string) (any, bool) {
	segs := strings.Split(path, ".")
	group, ok := v.Vars[segs[0]]
	if !ok {
		return nil, false
	}

	rest := segs[1:]
	if len(rest) == 0 {
		rest = []string{target}
	}

	var cur any = group
	for _, s := range rest {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[s]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

type Param struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Links       []Link
	Default     any
}

type Mixin struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Links       []Link
	Method      string
	Headers     Values
	Query       Values
	Form        Values
	Body        any
	RawBody     any
	Vars        map[string]any
	Auth        Auth
}

type Output struct {
	Name            string
	Comment         string
	Title           string
	Description     string
	Links           []Link
	Filter          OutputImpl
	IncludeMetadata bool
}

type Secret struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Links       []Link
	Provider    SecretProvider
}

type SecretProvider interface {
	secretProviderSigil()
}

type ExecSecret struct {
	Command string
}

type FileSecret struct {
	Path                       string
	PreserveTrailingWhitespace bool
}

type Flow struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Links       []Link
	Steps       []*Step
	Vars        map[string]any
}

type Step struct {
	Name        string
	Comment     string
	Title       string
	Description string
	Tags        []string
	Links       []Link
	Method      string
	Headers     Values
	Form        Values
	Body        any
	RawBody     any
	Vars        map[string]any
	Step        StepImpl
}

type StepImpl interface {
	stepImplSigil()
}

type SpecStep struct {
	Spec ServiceSpec
}

type URLStep struct {
	URL string
}

type OutputImpl interface {
	outputImplSigil()
}

type TemplateOutput struct {
	Text string
	File string
}

type JMESPathOutput struct {
	Query string
}

type XPathOutput struct {
	Query string
}

type DigOutput struct {
	Query string
}

type JSONOutput struct {
	Pretty bool
}

type XMLOutput struct {
	Pretty bool
}

type YAMLOutput struct {
}

type TSVOutput struct {
	Fields   []string
	Dig      string
	JMESPath string
	Comma    string
	UseCRLF  bool
}

type TableOutput struct {
	Fields              []string
	Dig                 string
	JMESPath            string
	MinWidth            int
	TabWidth            int
	Padding             int
	PadChar             string
	FilterHTML          bool
	AlignRight          bool
	Debug               bool
	StripEscape         bool
	DiscardEmptyColumns bool
}

type Client interface {
	Item
	clientSigil()
}

type GRPCClient struct {
	DisableReflection bool
	ProtoSet          string
	Plaintext         bool
}

type HTTPClient struct {
}

type WebSocketClient struct {
}

type Auth interface {
	authSigil()
}

type BasicAuth struct {
	User     string
	Password string
}

// ResolvedResource represents the resource which was selected by its name
type ResolvedResource struct {
	Service  *Service
	Resource *Resource
	Lineage  []*Resource
	Endpoint *Endpoint
	Server   *Server

	// Mixins are the mixins which were selected for the request, in the
	// order that they are applied.
	Mixins []*Mixin

	// Used are the mixins which the layers of the resource use
	Used UsedMixins

	Output  []*Output
	Secrets []*Secret
	Client  Client
	Params  []*Param
	model   *Model
}

// UsedMixins are the mixins which each layer of a resolved resource uses.  A
// mixin which a layer uses is applied just before that layer, so the values
// which the layer itself defines win.
type UsedMixins struct {
	Service  []*Mixin
	Lineage  [][]*Mixin
	Endpoint []*Mixin
	Server   []*Mixin
}

// All obtains all of the mixins which are used in the order that they apply
func (u UsedMixins) All() []*Mixin {
	res := slices.Clone(u.Service)
	for _, l := range u.Lineage {
		res = append(res, l...)
	}
	res = append(res, u.Endpoint...)
	return append(res, u.Server...)
}

var looksLikeURLPattern = regexp.MustCompile(`^(unix|https?)://`)

// New creates a new model from configuration file
func New(files ...config.FileOrModule) *Model {
	var modules []*Module
	for _, file := range files {
		modules = append(modules, newModule(file))
	}

	result := &Model{}
	for _, m := range modules {
		m.copyToModel(result)
	}

	slices.SortStableFunc(result.Services, serviceByName2)
	return result
}

func newModule(in config.FileOrModule) *Module {
	services := []*Service{}
	varSets := make([]*VarSet, 0)
	flows := make([]*Flow, 0)
	mixins := make([]*Mixin, 0)

	for _, file := range filesFromFileOrModule(in) {
		defs, uses := splitMixins(file.Mixins)
		mixins = append(mixins, defs...)

		if file.Service != nil {
			svc := service(*file.Service)
			services = append(services, svc)

			// Top-level mixins of a file which defines one service belong to
			// that service, though definitions also remain available by
			// their unqualified names
			svc.Mixins = append(svc.Mixins, defs...)
			svc.UseMixins = append(svc.UseMixins, uses...)
		}
		for _, s := range file.Services {
			services = append(services, service(s))
		}
		for _, v := range file.VarSets {
			varSets = append(varSets, varSet(v))
		}
		for _, v := range file.Flows {
			flows = append(flows, flow(v))
		}
	}
	return &Module{
		services: services,
		varSets:  varSets,
		flows:    flows,
		mixins:   mixins,
	}
}

func filesFromFileOrModule(in config.FileOrModule) []*config.File {
	if mod, ok := in.(*config.Module); ok {
		return mod.Files
	}
	return []*config.File{in.(*config.File)}
}

func serviceByName2(x, y *Service) int {
	return cmp.Compare(x.Name, y.Name)
}

func (s *Service) Server(name string) (*Server, bool) {
	for _, c := range s.Servers {
		if c.Name == name {
			return c, true
		}
	}
	return nil, false
}

func (m *Model) Service(name string) (*Service, bool) {
	svc, ok := m.servicesByName()[name]
	return svc, ok
}

func (m *Model) Server(spec ServiceSpec) (*Server, bool) {
	svc, ok := m.Service(spec.ServiceName())
	if !ok {
		return nil, false
	}
	if len(spec) < 2 {
		if len(svc.Servers) == 0 {
			return nil, false
		}
		return svc.Servers[0], true
	}
	return svc.Server(spec[1])
}

func (m *Model) VarSet(name string) (*VarSet, bool) {
	svc, ok := m.varSetsByName()[name]
	return svc, ok
}

// Mixin obtains the mixin with the given name.  The name is either the name
// of a mixin defined at the top level or a qualified name such as
// @example/gateway.auth, which names the mixin auth defined by the service
// @example/gateway.
func (m *Model) Mixin(name string) (*Mixin, bool) {
	return m.mixinFrom(nil, name)
}

func (m *Model) mixinFrom(svc *Service, name string) (*Mixin, bool) {
	if svcName, mixinName, ok := strings.Cut(name, "."); ok {
		owner, ok := m.Service(svcName)
		if !ok {
			return nil, false
		}
		return owner.Mixin(mixinName)
	}
	if svc != nil {
		if mx, ok := svc.Mixin(name); ok {
			return mx, true
		}
	}
	mx, ok := m.mixinsByName()[name]
	return mx, ok
}

// Mixin obtains the mixin which the service defines with the given name.
func (s *Service) Mixin(name string) (*Mixin, bool) {
	for _, mx := range s.Mixins {
		if mx.Name == name {
			return mx, true
		}
	}
	return nil, false
}

func (m *Model) Flow(name string) (*Flow, bool) {
	for _, f := range m.Flows {
		if f.Name == name {
			return f, true
		}
	}
	return nil, false
}

func (m *Model) servicesByName() map[string]*Service {
	if m.cacheByName == nil {
		m.cacheByName = map[string]*Service{}
		for _, v := range m.Services {
			if v.Name != "" {
				m.cacheByName[v.Name] = v
			}
		}
	}
	return m.cacheByName
}

func (m *Model) varSetsByName() map[string]*VarSet {
	if m.cacheVarSetsByName == nil {
		m.cacheVarSetsByName = map[string]*VarSet{}
		for _, v := range m.VarSets {
			if v.Name != "" {
				m.cacheVarSetsByName[v.Name] = v
			}
		}
	}
	return m.cacheVarSetsByName
}

func (m *Model) mixinsByName() map[string]*Mixin {
	if m.cacheMixinsByName == nil {
		m.cacheMixinsByName = map[string]*Mixin{}
		for _, v := range m.Mixins {
			if v.Name != "" {
				m.cacheMixinsByName[v.Name] = v
			}
		}
	}
	return m.cacheMixinsByName
}

// Resolve locates the resource named by the spec, optionally within the named
// server and using the given request method.  Any mixins which are named are
// applied as the last layer of the resolution.
func (m *Model) Resolve(spec ServiceSpec, server string, method string, mixins ...string) (*ResolvedResource, error) {
	if len(spec) == 0 {
		return nil, fmt.Errorf("no service specified")
	}
	svc, ok := m.Service(spec[0])
	if !ok {
		return nil, fmt.Errorf("service not found: %q", spec[0])
	}

	var svr *Server
	if len(svc.Servers) > 0 {
		svr = svc.Servers[0]
		if server != "" {
			svr, ok = svc.Server(server)
			if !ok {
				return nil, fmt.Errorf("no server %q defined for service %q", server, svc.Name)
			}
		}
	}

	selected, err := m.selectMixins(svc, mixins)
	if err != nil {
		return nil, err
	}

	lineage := []*Resource{svc.Resource}
	current := svc.Resource
	for i, p := range spec[1:] {
		current, ok = current.Resource(p)
		if !ok {
			path := ServiceSpec(spec[0 : i+2]).Path()
			return nil, fmt.Errorf("resource not found: %q", path)
		}
		lineage = append(lineage, current)
	}

	// A mixin can name the request method, though an explicit method wins
	ep := findEndpointOrDefault(current, cmp.Or(method, mixinMethod(selected)), spec)
	if ep == nil {
		// TODO It may be the case that this implies GET
		return nil, fmt.Errorf("no endpoint defined for %v", spec.Path())
	}

	used, err := m.usedMixins(svc, lineage, ep, svr)
	if err != nil {
		return nil, err
	}

	rr := &ResolvedResource{
		Service:  svc,
		Resource: lineage[len(lineage)-1],
		Lineage:  lineage,
		Endpoint: ep,
		Server:   svr,
		Mixins:   selected,
		Used:     used,
		model:    m,
	}
	rr.Output = resolveOutput(rr)
	rr.Secrets = resolveSecrets(rr)
	rr.Client = resolveClient(rr)
	rr.Params = resolveParams(rr)
	return rr, nil
}

// selectMixins looks up each mixin by name from within the service,
// preserving the order in which they were named
func (m *Model) selectMixins(svc *Service, names []string) ([]*Mixin, error) {
	if len(names) == 0 {
		return nil, nil
	}

	res := make([]*Mixin, len(names))
	for i, name := range names {
		mx, ok := m.mixinFrom(svc, name)
		if !ok {
			return nil, fmt.Errorf("mixin not found: %q", name)
		}
		res[i] = mx
	}
	return res, nil
}

// usedMixins looks up the mixins which each layer uses.  A mixin which more
// than one layer uses is applied only once, at the first layer to use it.
func (m *Model) usedMixins(svc *Service, lineage []*Resource, ep *Endpoint, svr *Server) (UsedMixins, error) {
	var (
		res  UsedMixins
		errs []error
		seen = map[*Mixin]bool{}
	)
	use := func(names []string) []*Mixin {
		var mixins []*Mixin
		for _, name := range names {
			mx, ok := m.mixinFrom(svc, name)
			if !ok {
				errs = append(errs, fmt.Errorf("mixin not found: %q", name))
				continue
			}
			if !seen[mx] {
				seen[mx] = true
				mixins = append(mixins, mx)
			}
		}
		return mixins
	}

	res.Service = use(svc.UseMixins)
	res.Lineage = make([][]*Mixin, len(lineage))
	for i, l := range lineage {
		res.Lineage[i] = use(l.UseMixins)
	}
	res.Endpoint = use(ep.UseMixins)
	if svr != nil {
		res.Server = use(svr.UseMixins)
	}
	return res, errors.Join(errs...)
}

// mixinMethod obtains the request method which the mixins name, where the
// last one to name it wins
func mixinMethod(mixins []*Mixin) string {
	var res string
	for _, mx := range mixins {
		res = cmp.Or(mx.Method, res)
	}
	return res
}

func (r *Resource) Resource(name string) (*Resource, bool) {
	for _, c := range r.Resources {
		if c.Name == name {
			return c, true
		}
	}
	return nil, false
}

func (r *Resource) Endpoint(m string) (*Endpoint, bool) {
	for _, c := range r.Endpoints {
		if strings.EqualFold(c.Method, m) {
			return c, true
		}
	}
	return nil, false
}

func resolveLinks(links []Link, base string, vars map[string]any) []Link {
	for i := range links {
		if links[i].IsTemplate {
			url, err := resolveURL(base, []string{links[i].HRef}, vars)
			if err == nil {
				links[i].HRef = url.String()
			}
		}
	}
	return links
}

func resolveURL(base string, prefix []string, vars map[string]any) (*url.URL, error) {
	// Treat as absolute URI when it is qualified
	if len(prefix) > 0 && looksLikeURLPattern.MatchString(prefix[0]) {
		base = prefix[0]
		prefix = prefix[1:]
	}

	if base != "" && len(prefix) > 0 {
		base += "/"
	}

	template := base + path.Join(prefix...)

	tt, err := uritemplates.Parse(template)
	if err != nil {
		return nil, err
	}

	expanded, err := tt.Expand(vars)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(expanded)
	if err != nil {
		return nil, err
	}

	return u.JoinPath(), nil
}

func mergeQuery(u *url.URL, newVals url.Values) {
	if u == nil {
		return
	}
	// Parse existing query parameters
	q := u.Query()

	// Merge new values
	for key, vals := range newVals {
		for _, v := range vals {
			q.Add(key, v) // Append instead of overwriting
		}
	}

	// Encode back into the URL
	u.RawQuery = q.Encode()
}

func resolveClient(r *ResolvedResource) Client {
	var client Client = &HTTPClient{}

	if r.Service != nil && r.Service.Client != nil {
		client = r.Service.Client
	}

	// TODO Allow combinations of client via lineage
	return client
}

func resolveOutput(r *ResolvedResource) []*Output {
	return locate(
		r,
		reduceOutput,
		[]*Output{},
		(*Endpoint).output,
		(*Resource).output,
		(*Server).output,
		(*Service).output,
		nil,
	)
}

func resolveSecrets(r *ResolvedResource) []*Secret {
	return locate(
		r,
		reduceSecrets,
		[]*Secret{},
		nil,
		nil,
		(*Server).secrets,
		(*Service).secrets,
		nil,
	)
}

func resolveHeaders(r *ResolvedResource) http.Header {
	return locate(
		r,
		reduceValues,
		Values{},
		func(d *Endpoint) Values { return d.Headers },
		func(r *Resource) Values { return r.Headers },
		func(s *Server) Values { return s.Headers },
		nil,
		func(m *Mixin) Values { return m.Headers },
	).ToHeader()
}

func resolveQuery(r *ResolvedResource) url.Values {
	return locate(
		r,
		reduceValues,
		Values{},
		func(d *Endpoint) Values { return d.Query },
		func(r *Resource) Values { return r.Query },
		func(s *Server) Values { return s.Query },
		nil,
		func(m *Mixin) Values { return m.Query },
	).ToURLValues()
}

func resolveVars(r *ResolvedResource) map[string]any {
	return locate(
		r,
		reduceVars,
		map[string]any{},
		func(d *Endpoint) map[string]any { return d.Vars },
		func(r *Resource) map[string]any { return r.Vars },
		func(s *Server) map[string]any { return s.Vars },
		func(s *Service) map[string]any { return s.Vars },
		func(m *Mixin) map[string]any { return m.Vars },
	)
}

func resolveParamDefaults(r *ResolvedResource) map[string]any {
	return locate(
		r,
		reduceParamDefaults,
		map[string]any{},
		func(d *Endpoint) map[string]any { return paramDefaults(d.Params) },
		func(r *Resource) map[string]any { return paramDefaults(r.Params) },
		func(s *Server) map[string]any { return paramDefaults(s.Params) },
		func(s *Service) map[string]any { return paramDefaults(s.Params) },
		nil,
	)
}

func paramDefaults(params []*Param) map[string]any {
	var res map[string]any
	for _, p := range params {
		if p.Name == "" || p.Default == nil {
			continue
		}
		if res == nil {
			res = map[string]any{}
		}
		res[p.Name] = p.Default
	}
	return res
}

func reduceParamDefaults(x, y map[string]any) map[string]any {
	maps.Copy(x, y)
	return x
}

func resolveLinks2(r *ResolvedResource) []Link {
	var result []Link
	if r.Server != nil {
		result = append(result, r.Server.Links...)
	}
	if r.Service != nil {
		result = append(result, r.Service.Links...)
	}
	for _, l := range r.Lineage {
		result = append(result, l.Links...)
	}
	if r.Endpoint != nil {
		result = append(result, r.Endpoint.Links...)
	}
	for _, m := range r.Used.All() {
		result = append(result, m.Links...)
	}
	for _, m := range r.Mixins {
		result = append(result, m.Links...)
	}
	return result
}

func resolveAuth(r *ResolvedResource) Auth {
	return locate(
		r,
		reduceAuth,
		nil,
		(*Endpoint).auth,
		(*Resource).auth,
		(*Server).auth,
		(*Service).auth,
		(*Mixin).auth,
	)
}

func resolveParams(r *ResolvedResource) []*Param {
	return locate(
		r,
		reduceParams,
		[]*Param{},
		(*Endpoint).params,
		(*Resource).params,
		(*Server).params,
		(*Service).params,
		nil,
	)
}

// locate reduces a value across each layer of the resolved resource, from the
// broadest to the most specific.  The mixins which a layer uses are applied
// just before that layer.  Mixins, which the caller selected explicitly, are
// the last layer of all.
func locate[T any](
	r *ResolvedResource,
	reducer func(T, T) T,
	initial T,
	onEndpoint func(*Endpoint) T,
	onResource func(*Resource) T,
	onServer func(*Server) T,
	onService func(*Service) T,
	onMixin func(*Mixin) T) T {

	res := initial
	applyMixins := func(mixins []*Mixin) {
		if onMixin != nil {
			for _, m := range mixins {
				res = reducer(res, onMixin(m))
			}
		}
	}

	applyMixins(r.Used.Service)
	if onService != nil && r.Service != nil {
		res = reducer(res, onService(r.Service))
	}

	for i, l := range r.Lineage {
		if i < len(r.Used.Lineage) {
			applyMixins(r.Used.Lineage[i])
		}
		if onResource != nil {
			res = reducer(res, onResource(l))
		}
	}

	applyMixins(r.Used.Endpoint)
	if onEndpoint != nil && r.Endpoint != nil {
		res = reducer(res, onEndpoint(r.Endpoint))
	}

	applyMixins(r.Used.Server)
	if onServer != nil && r.Server != nil {
		res = reducer(res, onServer(r.Server))
	}

	applyMixins(r.Mixins)
	return res
}

func newRawContent(data any) httpclient.Content {
	return httpclient.NewRawContent(bodyToBytes(data))
}

func findEndpointOrDefault(resource *Resource, method string, spec ServiceSpec) *Endpoint {
	if method != "" {
		ep, ok := resource.Endpoint(method)
		if !ok {
			log.Warnf("warning: method %s is not defined for resource %s", method, spec.Path())
		}
		return ep
	}
	if len(resource.Endpoints) > 0 {
		return resource.Endpoints[0]
	}
	return nil
}

func (e *Endpoint) auth() Auth { return e.Auth }
func (r *Resource) auth() Auth { return r.Auth }
func (s *Server) auth() Auth   { return s.Auth }
func (s *Service) auth() Auth  { return s.Auth }
func (m *Mixin) auth() Auth    { return m.Auth }

func (e *Endpoint) output() []*Output { return e.Output }
func (r *Resource) output() []*Output { return r.Output }
func (s *Server) output() []*Output   { return s.Output }
func (s *Service) output() []*Output  { return s.Output }

func (s *Server) secrets() []*Secret  { return s.Secrets }
func (s *Service) secrets() []*Secret { return s.Secrets }

func (e *Endpoint) params() []*Param { return e.Params }
func (r *Resource) params() []*Param { return r.Params }
func (s *Server) params() []*Param   { return s.Params }
func (s *Service) params() []*Param  { return s.Params }

func reduceAuth(x, y Auth) Auth {
	if y == nil {
		return x
	}

	// If the operand specifies a different value from the union, it
	// automatically wins
	if sameType(x, y) {
		switch bx := x.(type) {
		case *BasicAuth:
			by := y.(*BasicAuth)
			return &BasicAuth{
				User:     cmp.Or(by.User, bx.User),
				Password: cmp.Or(by.Password, bx.Password),
			}
		}
	}
	return y
}

func reduceVars(x, y map[string]any) map[string]any {
	maps.Copy(x, y)
	return x
}

func reduceOutput(x, y []*Output) []*Output {
	byName := make(map[string]*Output)
	for _, o := range x {
		if o.Name != "" {
			byName[o.Name] = o
		}
	}

	// Merge or append from y
	for _, o := range y {
		if o.Name != "" {
			if existing, ok := byName[o.Name]; ok {
				// Filter at closer level (y) wins
				if o.Filter != nil {
					existing.Filter = o.Filter
				}
			} else {
				byName[o.Name] = o
				x = append(x, o)
			}
		} else {
			// Unnamed outputs are always appended
			x = append(x, o)
		}
	}

	return x
}

func reduceSecrets(x, y []*Secret) []*Secret {
	byName := make(map[string]int)
	for i, s := range x {
		if s.Name != "" {
			byName[s.Name] = i
		}
	}

	// Closer level (y) wins for secrets with the same name
	for _, s := range y {
		if idx, ok := byName[s.Name]; ok && s.Name != "" {
			x[idx] = s
		} else {
			if s.Name != "" {
				byName[s.Name] = len(x)
			}
			x = append(x, s)
		}
	}
	return x
}

func reduceParams(x, y []*Param) []*Param {
	byName := make(map[string]*Param)
	for _, p := range x {
		if p.Name != "" {
			byName[p.Name] = p
		}
	}

	// Aggregate by unique names, but do not merge metadata from inherited contexts
	for _, p := range y {
		if p.Name != "" {
			if _, ok := byName[p.Name]; !ok {
				byName[p.Name] = p
				x = append(x, p)
			}
			// If the param already exists, keep the first one (from x)
			// Do not merge metadata from inherited contexts
		}
	}

	return x
}

func sameType(x, y any) bool {
	return reflect.TypeOf(x) == reflect.TypeOf(y)
}

func (*GRPCClient) clientSigil()      {}
func (*HTTPClient) clientSigil()      {}
func (*WebSocketClient) clientSigil() {}

func (*GRPCClient) itemSigil()      {}
func (*HTTPClient) itemSigil()      {}
func (*WebSocketClient) itemSigil() {}

func (*BasicAuth) authSigil() {}

func (*ExecSecret) secretProviderSigil() {}
func (*FileSecret) secretProviderSigil() {}

func (*TemplateOutput) outputImplSigil() {}
func (*JMESPathOutput) outputImplSigil() {}
func (*XPathOutput) outputImplSigil()    {}
func (*DigOutput) outputImplSigil()      {}
func (*JSONOutput) outputImplSigil()     {}
func (*XMLOutput) outputImplSigil()      {}
func (*YAMLOutput) outputImplSigil()     {}
func (*TSVOutput) outputImplSigil()      {}
func (*TableOutput) outputImplSigil()    {}

func (*SpecStep) stepImplSigil() {}
func (*URLStep) stepImplSigil()  {}
