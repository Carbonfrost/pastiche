package model

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"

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

	// Param defaults are the final fallback, so any var overrides them
	combinedVars := resolveParamDefaults(r)
	maps.Copy(combinedVars, resolveVars(r))
	maps.Copy(combinedVars, b.vars)

	scope := &expanderScope{
		vars:    combinedVars,
		model:   b.model,
		context: b.context,
		logins:  b.logins,
		server:  serverName(r),
		secrets: r.Secrets,
	}
	expander := scope.expander(nil)

	links := resolveLinks(
		expandLinks(resolveLinks2(r), expander),
		fmt.Sprint(baseURITemplate),
		combinedVars,
	)

	var (
		body        io.ReadCloser
		contentType string
	)
	if content := bodyContent(r, scope); content != nil {
		body = io.NopCloser(content.Read())
		contentType = content.ContentType()
	}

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

// bodyContent obtains the content of the request body from the most specific
// layer which defines one.  A mixin, which the caller selected explicitly, is
// more specific than the endpoint or the resource.  A mixin which the endpoint
// or the resource uses is less specific than the one which uses it.
func bodyContent(r *ResolvedResource, scope *expanderScope) httpclient.Content {
	fromMixins := func(mixins []*Mixin) httpclient.Content {
		for _, m := range slices.Backward(mixins) {
			if content := newContent(m.Form, m.Body, m.RawBody, scope); content != nil {
				return content
			}
		}
		return nil
	}

	if content := fromMixins(r.Mixins); content != nil {
		return content
	}
	if ep := r.Endpoint; ep != nil {
		if content := newContent(ep.Form, ep.Body, ep.RawBody, scope); content != nil {
			return content
		}
		if content := fromMixins(r.Used.Endpoint); content != nil {
			return content
		}
	}
	if res := r.Resource; res != nil {
		if content := newContent(res.Form, res.Body, res.RawBody, scope); content != nil {
			return content
		}
		if n := len(r.Used.Lineage); n > 0 {
			return fromMixins(r.Used.Lineage[n-1])
		}
	}
	return nil
}

// newContent obtains the content which one layer defines, preferring the form
// over the templated body over the raw body
func newContent(form Values, body any, rawBody any, scope *expanderScope) httpclient.Content {
	if form != nil {
		return newFormContent(form.toMap(), scope)
	}
	if body != "" {
		return newTemplateContent(body, scope)
	}
	if rawBody != "" {
		return newRawContent(rawBody)
	}
	return nil
}
