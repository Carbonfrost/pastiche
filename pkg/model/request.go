package model

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Carbonfrost/joe-cli-http/httpclient"
	"github.com/Carbonfrost/joe-cli-http/uritemplates"
	e "github.com/Carbonfrost/joe-cli/extensions/expr/expander"
)

type Request struct {
	URL  *url.URL
	Body io.ReadCloser

	// ContentType is the media type of the body, when it is known
	ContentType string

	Headers  http.Header
	Vars     map[string]any
	Links    []Link
	Auth     Auth
	Expander e.Interface
}

type RequestOption interface {
	apply(*requestBuilder)
}

func NewRequest(r *ResolvedResource, opts ...RequestOption) (*Request, error) {
	b := &requestBuilder{
		baseURL: func() (*uritemplates.URITemplate, error) {
			// Treat server baseURL as a potential URI template
			if r.Server == nil {
				return nil, nil
			}
			return uritemplates.Parse(r.Server.BaseURL)
		},
	}

	for _, o := range opts {
		if o == nil {
			continue
		}
		o.apply(b)
	}
	return b.build(r)
}

func WithBaseURL(baseURL string) RequestOption {
	if baseURL == "" {
		return nil
	}
	return requestOption(func(r *requestBuilder) {
		r.baseURL = func() (*uritemplates.URITemplate, error) {
			baseURITemplate, _ := uritemplates.Parse(baseURL)
			return baseURITemplate, nil
		}
	})
}

func WithVars(vars map[string]any) RequestOption {
	return requestOption(func(r *requestBuilder) {
		r.vars = vars
	})
}

// WithModel makes the model available so that the "var" expander can resolve
// qualified names from any varset in the model rather than only from vars.
func WithModel(m *Model) RequestOption {
	return requestOption(func(r *requestBuilder) {
		r.model = m
	})
}

func WithContext(vs *VarSet) RequestOption {
	return requestOption(func(r *requestBuilder) {
		r.context = vs
	})
}

type requestOption func(*requestBuilder)

func (o requestOption) apply(r *requestBuilder) {
	o(r)
}

type requestBuilder struct {
	baseURL func() (*uritemplates.URITemplate, error)
	vars    map[string]any
	model   *Model
	context *VarSet
	logins  LoginProvider
}

func (b *requestBuilder) build(r *ResolvedResource) (*Request, error) {
	prefix := make([]string, len(r.Lineage))
	for i, c := range r.Lineage {
		prefix[i] = fmt.Sprint(c.URITemplate)
	}

	baseURITemplate, err := b.baseURL()
	if err != nil {
		return nil, err
	}

	combinedVars := resolveVars(r)
	maps.Copy(combinedVars, b.vars)

	expander := e.Compose(
		e.Prefix("env", e.Env()),
		e.Prefix("secret", newSecretExpander(r.Secrets)),
		e.Prefix("context", contextExpander(b.context)),
		e.Prefix("login", newLoginExpander(b.logins, serverName(r))),
		e.Prefix("var", varExpander(combinedVars, b.model)),
		e.Map(combinedVars),
	)

	links := resolveLinks(
		expandLinks(resolveLinks2(r), expander),
		fmt.Sprint(baseURITemplate),
		combinedVars,
	)

	var contentType string
	body := func() io.ReadCloser {
		content := bodyContent(r, combinedVars)
		if content == nil {
			return nil
		}

		contentType = content.ContentType()
		return io.NopCloser(content.Read())
	}()

	base := fmt.Sprint(baseURITemplate)
	u, err := resolveURL(base, prefix, combinedVars)
	mergeQuery(u, expandHeader(resolveQuery(r), expander))

	if err != nil {
		return nil, err
	}

	return &Request{
		URL:         u,
		Vars:        combinedVars,
		Headers:     expandHeader(resolveHeaders(r), expander),
		Body:        body,
		ContentType: contentType,
		Links:       links,
		Auth:        expandAuth(resolveAuth(r), expander),
		Expander:    expander,
	}, nil
}

func serverName(r *ResolvedResource) string {
	if r.Server == nil {
		return ""
	}
	return r.Server.Name
}

func contextExpander(vs *VarSet) e.Interface {
	if vs == nil {
		return e.Nil
	}
	return e.Dig(vs.Vars)
}

func varExpander(vars map[string]any, mo *Model) e.Interface {
	base := e.Map(vars)
	if mo == nil {
		return base
	}
	return e.Func(func(k string) any {
		name, path, ok := strings.Cut(k, ".")
		if ok && strings.HasPrefix(name, "@") {
			if vs, ok := mo.VarSet(name); ok {
				return e.Dig(vs.Vars).Expand(path)
			}
			return nil
		}
		return base.Expand(k)
	})
}

// bodyContent obtains the content of the request body from the most specific
// layer which defines one.  A mixin, which the caller selected explicitly, is
// more specific than the endpoint or the resource.
func bodyContent(r *ResolvedResource, vars map[string]any) httpclient.Content {
	for _, m := range slices.Backward(r.Mixins) {
		if content := newContent(m.Form, m.Body, m.RawBody, vars); content != nil {
			return content
		}
	}
	if ep := r.Endpoint; ep != nil {
		if content := newContent(ep.Form, ep.Body, ep.RawBody, vars); content != nil {
			return content
		}
	}
	if res := r.Resource; res != nil {
		return newContent(res.Form, res.Body, res.RawBody, vars)
	}
	return nil
}

// newContent obtains the content which one layer defines, preferring the form
// over the templated body over the raw body
func newContent(form Values, body any, rawBody any, vars map[string]any) httpclient.Content {
	if form != nil {
		return newFormContent(form.toMap(), vars)
	}
	if body != "" {
		return newTemplateContent(body, vars)
	}
	if rawBody != "" {
		return newRawContent(rawBody)
	}
	return nil
}
