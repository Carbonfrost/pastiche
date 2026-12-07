// Copyright 2025, 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package client

import (
	"context"
	"fmt"
	"io"
	"os"

	cli "github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli-http/httpclient"
	"github.com/Carbonfrost/joe-cli-http/uritemplates"
	"github.com/Carbonfrost/joe-cli/extensions/bind"
	"github.com/Carbonfrost/pastiche/pkg/contextual"
	"github.com/Carbonfrost/pastiche/pkg/grpcclient"
	"github.com/Carbonfrost/pastiche/pkg/internal/build"
	"github.com/Carbonfrost/pastiche/pkg/model"
	modelhistory "github.com/Carbonfrost/pastiche/pkg/model/history"
	"github.com/Carbonfrost/pastiche/pkg/workspace/logs"
)

//go:generate go tool counterfeiter -generate

// Client provides the Pastiche client, which can invoke underlying HTTP or gRPC
// services
type Client struct {
	cli.Action

	http            *httpclient.Client
	grpc            *grpcclient.Client
	clientType      Type
	filter          Filter
	includeMetadata bool

	locationResolver httpclient.LocationResolver
}

// Option identifies a client option
type Option func(*Client)

const (
	servicesKey contextKey = "pastiche.client"
)

// New initializes a new client with the given set of options.
func New(opts ...Option) *Client {
	res := &Client{}
	res.Apply(opts...)

	sr := res.locationResolver
	client := httpclient.New(
		httpclient.WithUserAgent(build.DefaultUserAgent()),
		httpclient.WithLocationResolver(
			sr,
		),
		httpclient.WithDownloaderMiddleware(res.filterResponse),
		httpclient.WithDownloaderMiddleware(res.historyLogMiddleware),
	)

	res.http = client
	res.grpc = grpcclient.New(
		grpcclient.WithLocationResolver(
			sr,
		),
	)
	res.Action = defaultAction(res)
	return res
}

func (c *Client) Apply(opts ...Option) {
	for _, o := range opts {
		o(c)
	}
}

func (c *Client) filterResponse(_ context.Context, d httpclient.Downloader) httpclient.Downloader {
	var history historyGenerator

	if f, ok := c.filter.(IncludeMetadataFilter); c.includeMetadata || (ok && f.IncludeMetadata()) {
		history = c.historyLog
	}

	return NewFilterDownloader(c.filter, d, history)
}

func (c *Client) historyLogMiddleware(_ context.Context, d httpclient.Downloader) httpclient.Downloader {
	return newHistoryDownloader(d, c.historyLog)
}

// Type gets the client type that was requested
func (c *Client) Type() Type {
	return c.clientType
}

func (c *Client) Pipeline() cli.Action {
	return c.Action
}

// FromContext obtains the client stored in the context
func FromContext(c context.Context) *Client {
	return c.Value(servicesKey).(*Client)
}

func defaultAction(c *Client) cli.Action {
	return cli.Pipeline(
		c.http,
		cli.RemoveArg(0), // Remove URL contributed by http client

		c.grpc,
		cli.RemoveArg(0), // Remove address and symbol contributed by client
		cli.RemoveArg(0),

		cli.Customize(
			"-cert",
			cli.RemoveAlias("E"), // being used by --param-env
		),

		FilterRegistry,
		FlagsAndArgs(),
		ContextValue(c),
	)
}

// ContextValue provides an action which sets the client into the context.
func ContextValue(c *Client) cli.Action {
	return cli.WithContextValue(servicesKey, c)
}

// FlagsAndArgs provides an action which sets up flags and args used by the client.
// Despite its name, the action contributes no args.
func FlagsAndArgs() cli.Action {
	return cli.Pipeline(
		// Remove --header, --plaintext contributed by each client, which is replaced by
		// SetHeader that binds to both
		// TODO In joe-cli@futures, should be possible to use WithCommand here
		cli.ProvideValueInitializer(nil, "__finalize__",
			cli.Pipeline(
				removeFlag(httpclient.LookupID, httpclient.IDHeader),
				removeFlag(grpcclient.LookupID, grpcclient.IDHeader),
				removeFlag(httpclient.LookupID, httpclient.IDPlaintext),
				removeFlag(grpcclient.LookupID, grpcclient.IDPlaintext),

				// TODO In joe-cli@futures,  this should be WithCommand and should remove flags on matching criteria not just name
				cli.RemoveFlag("no-plaintext"),
			),
		),

		cli.AddFlags([]*cli.Flag{
			{Uses: ListFilters()},
			{Uses: SetFilter()},
			{Uses: SetType()},
			{Uses: SetIncludeMetadata()},
			{Uses: SetHeader()},
			{Uses: SetPlaintext()},
			{
				Name:      "context",
				Aliases:   []string{"c"}, // TODO This should be -k once we consider removing --insecure via joe-cli-http@futures
				UsageText: "NAME",
				HelpText:  "Use the varset {NAME} as context for resolving --context-param; defaults to the service name unless PATH is fully qualified",
				Value:     new(string),
				Category:  requestOptions,
			},
			{Uses: SetContextParam()},
		}...),
	)
}

// SetHeader provides an action which sets a header on both the HTTP and gRPC
// clients.
func SetHeader(v ...*httpclient.HeaderValue) cli.Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "header",
			Aliases:  []string{"H"},
			HelpText: "Sets header to {NAME} and {VALUE}",
			Category: requestOptions,
			Options:  cli.EachOccurrence,
		},
		bind.Action(httpclient.AddRequestHeader, bind.Exact(v...)),
		bind.Action(grpcclient.AddHeader, bind.Exact(v...)),
	)
}

// SetPlaintext provides an action which disables TLS on both the HTTP and gRPC clients
func SetPlaintext(v ...bool) cli.Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "plaintext",
			HelpText: "Assume HTTP when otherwise not implied by TLS options",
			Category: requestOptions,
			Options:  cli.No,
		},
		bind.Action(httpclient.WithSecure, bind.Exact(v...).(*bind.BoolBinder).Negated()),
		bind.Action(grpcclient.WithPlaintext, bind.Exact(v...)),
	)
}

func (c *Client) SetFilter(f Filter) error {
	c.filter = f
	return nil
}

func (c *Client) SetType(t Type) error {
	c.clientType = t
	return nil
}

func (c *Client) SetIncludeMetadata(t bool) error {
	c.includeMetadata = t
	return nil
}

func (c *Client) SetVarFromEnvVar(v *uritemplates.Var) error {
	v = VarFromEnv(v)
	return c.locationResolver.AddVar(v.Name, v.Value)
}

func (c *Client) AddContextParam(v *cli.NameValue) error {
	lr, ok := c.locationResolver.(LocationResolver)
	if !ok {
		return nil
	}
	return lr.AddContextParam(v.Name, v.Value)
}

// VarFromEnv interprets the value of the URI template variable as an
// environment variable.
func VarFromEnv(v *uritemplates.Var) *uritemplates.Var {
	switch value := v.Value.(type) {
	case map[string]any:
		values := make(map[string]any)
		for k, v := range value {
			values[k] = os.Getenv(fmt.Sprint(v))
		}
		return uritemplates.MapVar(v.Name, values)

	case []any:
		values := make([]any, len(value))
		for i := range value {
			values[i] = os.Getenv(fmt.Sprint(value[i]))
		}
		return uritemplates.ArrayVar(v.Name, values...)
	default:
		return uritemplates.StringVar(v.Name, os.Getenv(fmt.Sprint(v.Value)))
	}
}

func (c *Client) historyLog(ctx context.Context, r *httpclient.Response) (*logs.Entry, io.Writer) {
	resolver := c.locationResolver.(*serviceResolver)
	req, _ := resolver.resolveRequest(ctx)
	entry, bodyWriter := modelhistory.NewLogEntry( // TODO Would be better to separate input vars from compiled
		*resolver.root(ctx), // TODO To be persnickety, should be the exact request timing
		resolver.server(ctx),
		resolver.base,
		req,
		r,
	)
	return logs.NewEntry(entry), bodyWriter
}

func (o Option) Execute(c context.Context) error {
	o(FromContext(c))
	return nil
}

// WithLocationResolver sets the location resolver used by the client
func WithLocationResolver(value httpclient.LocationResolver) Option {
	return func(c *Client) {
		c.locationResolver = value
	}
}

// WithDefaultLocationResolver provides a client option which sets up the
// default location resolver, which uses the CLI arguments and flags named
// "service", "server", "method", and "mixin"
func WithDefaultLocationResolver() Option {
	sr := NewServiceResolver(
		func(ctx context.Context) *model.Model {
			return contextual.Workspace(ctx).Model()
		},
		lateBinding[*model.ServiceSpec]("service"),
		lateBinding[string]("server"),
		lateBinding[string]("method"),
		lateBinding[[]string]("mixin"),
		lateBinding[string]("context"),
	)
	return WithLocationResolver(sr)
}

func removeFlag[T comparable](filter func(target any) (T, bool), match T) cli.Action {
	return cli.ActionFunc(func(c *cli.Context) error {
		for _, f := range c.Command().Flags {
			if id, ok := filter(f); ok && id == match {
				return c.RemoveFlag(f)
			}
		}
		return fmt.Errorf("did not find flag %v", match)
	})
}

func withBinding[V any](binder func(*Client, V) error, args []V) cli.Action {
	return bind.Call2(binder, bind.FromContext(FromContext), bind.Exact(args...))
}

func lateBinding[V any](name string) func(context.Context) V {
	return func(c context.Context) V {
		ss := c.(*cli.Context).Value(name).(V)
		return ss
	}
}
