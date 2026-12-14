// Copyright 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package workspace

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli/extensions/bind"
	"github.com/Carbonfrost/joe-cli/extensions/config"
	"github.com/Carbonfrost/joe-cli/extensions/marshal"
	joecodec "github.com/Carbonfrost/joe-cli/extensions/marshal/codec"
	"github.com/Carbonfrost/joe-cli/extensions/template"
	"github.com/Carbonfrost/pastiche/pkg/model"
	"github.com/Carbonfrost/pastiche/pkg/workspace/logs"
	"github.com/juju/ansiterm"
)

// Action provides a workspace action
type Action = cli.Action

type DescribeParams struct {
	Spec   *model.ServiceSpec
	Kind   model.ItemKind
	Tags   []string
	Method string

	// List prints the names and kinds of the matching items rather than
	// their definitions
	List bool

	// Tree prints the names of the matching items as a tree rather than
	// their definitions
	Tree bool

	// Output encodes the definitions which are printed.  When nil, YAML is
	// used.  List and Output are mutually exclusive.
	Output joecodec.Interface
}

type InitParams struct {
	Name        string
	Title       string
	Description string
	Comment     string
	Tags        []string
}

func newParams[T any](action cli.Action, binder bind.Func[T]) bind.ActionBinder[T] {
	return bind.NewActionBinder(action, binder)
}

var httpMethods = []string{
	"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "CONNECT", "OPTIONS", "TRACE",
}

// Init provides the action for initializing a new service definition
func Init(paramsopt ...*InitParams) Action {
	params := exactOrUse(useInitParams, paramsopt)

	root := template.New(&generator{params: params})

	// TODO A bug in joe-cli@v0.21.0 requires this custom action
	root.Action = cli.Pipeline(
		cli.AddFlags([]*cli.Flag{
			{Uses: root.DryRunFlag()},
			{Uses: root.OverwriteFlag()},
		}...),
		cli.At(cli.ActionTiming, cli.ActionOf(root.Generate)),
	)

	return cli.Pipeline(
		cli.Prototype{
			Name:     "init",
			HelpText: "Initialize the current directory with a new service definition",
		},
		root,
		params,
	)
}

func useInitParams() bind.ActionBinder[*InitParams] {
	return newParams(cli.Pipeline(
		cli.Setup{
			Uses: cli.AddFlags([]*cli.Flag{
				{
					Name:     "name",
					HelpText: "Name of the service",
				},
				{
					Name:     "title",
					HelpText: "Title of the service",
				},
				{
					Name:     "description",
					HelpText: "Short description of the service",
				},
				{
					Name:     "comment",
					HelpText: "Short comment for the service",
				},
				{
					Name:     "tags",
					Aliases:  []string{"T"},
					Value:    cli.List(),
					HelpText: "Short comment for the service",
				},
				{
					Name:     "set",
					Aliases:  []string{"S"},
					HelpText: "Set a {0:PROPERTY} to {1:VALUE} on the service",
					Options:  cli.EachOccurrence,
					Uses: bind.Action2(
						func(name, value string) Action {
							return bind.Redirect(name, value)
						},
						bind.NameValue().Name(),
						bind.NameValue().Value(),
					),
				},
			}...),
		},
	),
		func(c *cli.Context) (*InitParams, error) {
			name, err := fallbackServiceName(c)
			return &InitParams{
				Name:        name,
				Title:       c.String("title"),
				Description: c.String("description"),
				Comment:     c.String("comment"),
				Tags:        c.List("tags"),
			}, err
		},
	)
}

// fallbackServiceName obtains the name of the service, which is the name of the
// current directory when the flag was not specified
func fallbackServiceName(c *cli.Context) (string, error) {
	name := c.String("name")
	if name == "" {
		name = "service"
		wd, err := os.Getwd()
		if err == nil {
			return filepath.Base(wd), nil
		}
	}
	return name, nil
}

func Env() Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "env",
			HelpText: "Display information about the Pastiche environment",
			Options:  cli.Exits,
			Value:    new(bool),
			Uses: cli.Pipeline(
				cli.AddFlags([]*cli.Flag{
					{
						Name: "output",
						Uses: marshal.SetOutput(),
					},
					{Uses: marshal.SetOutputArgument()},
					{
						Name:     "json",
						HelpText: "Print the env vars in json format",
						Value:    new(bool),
						Action:   marshal.SetOutput(unwrap(marshal.JSON.New(marshal.WithProviderDefaults()))),
					},
				}...),
				cli.AddArgs([]*cli.Arg{
					{
						Name:  "vars",
						Value: cli.List(),
					},
				}...),
			),
			Action: cli.IfMatch(
				cli.ContextFilterFunc(seenOutputFlags),
				bind.Call2(dumpEnv, bind.Context(), bind.List("vars")),
				config.PrintEnv(),
			),
		},
	)
}

func seenOutputFlags(c *cli.Context) bool {
	return c.Seen("output") || c.Seen("output-arg") || c.Seen("json")
}

func dumpEnv(c *cli.Context, vars []string) error {
	env := FromContext(c).environ()

	if len(vars) > 0 {
		env = filterMap(env, vars)
	}
	return marshal.DumpContext(c, env)
}

func filterMap(in map[string]string, vars []string) map[string]string {
	result := map[string]string{}
	for _, v := range vars {
		result[v] = in[v]
	}
	return result
}

// Log provides the action to access logs
func Log() Action {
	return cli.Pipeline(
		cli.Prototype{
			Name:     "log",
			Aliases:  []string{"logs"},
			HelpText: "Access request logs for the workspace",
			Uses: cli.AddFlags([]*cli.Flag{
				{Uses: logDelegate(logs.Clear)},
			}...),
			Action: cli.DisplayHelpScreen(),
		},
	)
}

func logDelegate(fn func(*logs.Log) Action) cli.ActionFunc {
	return func(c *cli.Context) error {
		return cli.Do(c, fn(FromContext(c).Log()))
	}
}

// Auth provides the action to manage logins
func Auth() Action {
	return cli.Pipeline(
		cli.Prototype{
			Name:     "auth",
			HelpText: "Manage logins for services in the workspace",
			Uses: cli.AddCommands([]*cli.Command{
				{Uses: Logout()},
				{Uses: Login()},
				{Uses: loginDelegate(ListLogins)},
			}...),
			Options: cli.ExpandSubcommandSynopses,
		},
	)
}

type LogoutParams struct {
	Server  string
	Service string
}

func useLogoutParams() bind.ActionBinder[*LogoutParams] {
	return newParams(cli.Pipeline(
		cli.Setup{
			Uses: cli.Pipeline(
				cli.AddArgs([]*cli.Arg{
					{
						Name:       "service",
						UsageText:  "SERVICE",
						HelpText:   "Name of the service to log out of",
						Value:      new(string),
						Completion: completeServices(),
					},
				}...),
				cli.AddFlags([]*cli.Flag{
					{
						Name:      "server",
						Aliases:   []string{"S"},
						UsageText: "NAME",
						HelpText:  "Log out of the specified server rather than the default server of the service",
						Value:     new(string),
					},
				}...),
			),
		},
	),
		func(c *cli.Context) (*LogoutParams, error) {
			service := c.String("service")

			// The service is required unless --expired or --all was used, which exit
			if !c.Seen("service") {
				if !c.Seen("all") && !c.Seen("expired") {
					return nil, &cli.ParseError{
						Code: cli.ExpectedArgument,
						Name: "service",
					}
				}
			}
			return &LogoutParams{
				Service: service,
				Server:  loginServer(c, service),
			}, nil
		},
	)
}

// ListLogins lists the stored logins, without their tokens
func ListLogins(p model.LoginProvider) Action {
	return cli.Pipeline(
		cli.Prototype{
			Name:     "list",
			Aliases:  []string{"ls"},
			HelpText: "List the stored logins",
			Action: func(c *cli.Context) error {
				items, err := p.ListLogins()
				if err != nil {
					return err
				}
				return listLogins(c.Stdout, items, time.Now())
			},
		},
	)
}

func listLogins(out io.Writer, items []*model.Login, now time.Time) error {
	if len(items) == 0 {
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSERVER\tEXPIRES")
	for _, l := range items {
		fmt.Fprintf(w, "%s\t%s\t%s\n", l.Name, cmp.Or(l.Server, "-"), loginExpires(l, now))
	}
	return w.Flush()
}

func loginExpires(l *model.Login, now time.Time) string {
	switch {
	case l.Expires == nil:
		return "never"
	case l.Expired(now):
		return l.Expires.Format(time.RFC3339) + " (expired)"
	default:
		return l.Expires.Format(time.RFC3339)
	}
}

// Logout removes the login for a service and server
func Logout(paramsopt ...*LogoutParams) Action {
	params := exactOrUse(useLogoutParams, paramsopt)
	return cli.Pipeline(
		cli.Prototype{
			Name:     "logout",
			HelpText: "Remove the login for a service",
			Uses: cli.Pipeline(
				cli.AddFlags([]*cli.Flag{
					{Uses: LogoutExpired()},
					{Uses: LogoutAll(), Options: cli.OrderFirst},
				}...),
			),
		},
		bind.Call2(clearLogin, loginsBinder(), params),
	)
}

func loginsBinder() bind.Binder[model.LoginProvider] {
	return bind.Seq(bind.FromContext(FromContext), func(w *Workspace) (model.LoginProvider, error) {
		return w.Logins(), nil
	})
}

// LogoutExpired removes all expired logins
func LogoutExpired() Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "expired",
			HelpText: "Remove all expired logins instead of the login for a service",
			Options:  cli.Exits,
			Value:    new(bool),
		},
		bind.Call((model.LoginProvider).GC, loginsBinder()),
	)
}

// LogoutAll removes all logins
func LogoutAll() Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "all",
			HelpText: "Remove all logins instead of the login for a service",
			Options:  cli.Exits,
			Value:    new(bool),
		},
		bind.Call((model.LoginProvider).ClearAllLogins, loginsBinder()),
	)
}

func clearLogin(p model.LoginProvider, params *LogoutParams) error {
	return p.ClearLogin(params.Service, params.Server)
}

func loginServer(c *cli.Context, service string) string {
	if c.Seen("server") {
		return c.String("server")
	}

	mo, err := FromContext(c).Load()
	if err != nil {
		return ""
	}
	if svr, ok := mo.Server(model.ServiceSpec{service}); ok {
		return svr.Name
	}
	return ""
}

func loginDelegate(fn func(model.LoginProvider) Action) cli.ActionFunc {
	return func(c *cli.Context) error {
		return cli.Do(c, fn(FromContext(c).Logins()))
	}
}

// SetDisableValidation disables validattion of configuration in the workspace
func SetDisableValidation() Action {
	return cli.Pipeline(
		&cli.Prototype{
			Name:     "disable-validation",
			HelpText: "Disable validation of configuration files",
			Value:    new(bool),
		},
		cli.At(cli.ActionTiming, DisableValidation()),
	)
}

// Describe provides the action for describing a resource
func Describe(paramsopt ...*DescribeParams) Action {
	params := exactOrUse(useDescribeParams, paramsopt)
	return cli.Pipeline(
		cli.Prototype{
			Name:     "describe",
			HelpText: "Describe resources within Pastiche workspace",
		},
		cli.HandleCommandNotFound(nil),
		bind.Call2(describeSpec, bind.Context(), params),
	)
}

func describeSpec(c *cli.Context, params *DescribeParams) error {
	return FromContext(c).Describe(c.Stdout, params)
}

// SearchCriteria obtains the criteria which the describe parameters select
func (p *DescribeParams) SearchCriteria() *model.SearchCriteria {
	return &model.SearchCriteria{
		Spec:        p.Spec,
		Kind:        p.Kind,
		IncludeTags: p.Tags,
		Method:      p.Method,
	}
}

func useDescribeParams() bind.ActionBinder[*DescribeParams] {
	return newParams(cli.Pipeline(
		cli.Setup{
			Uses: cli.Pipeline(
				cli.AddArg(&cli.Arg{
					Name:       "spec",
					Value:      new(model.ServiceSpec),
					Completion: completeServices(),
					Uses:       setDescription,
				}),
				cli.AddFlags([]*cli.Flag{
					{
						Name:     "tags",
						HelpText: "Filter items by tags",
						Aliases:  []string{"t"},
						Value:    new([]string),
					},
					{
						Name:       "method",
						Aliases:    []string{"X"},
						UsageText:  "NAME",
						HelpText:   "Search for endpoints which use the request method {NAME}",
						Value:      new(string),
						Completion: cli.ValueCompletion(httpMethods...),
					},
					{
						Name:     "endpoint",
						HelpText: "Search for endpoints",
						Value:    new(bool),
						Uses:     cli.Mutex("varset", "mixin", "flow", "all"),
					},
					{
						Name:     "varset",
						Aliases:  []string{"V"},
						HelpText: "Search for variable sets",
						Value:    new(bool),
						Uses:     cli.Mutex("endpoint", "mixin", "flow", "all"),
					},
					{
						Name:     "mixin",
						Aliases:  []string{"M"},
						HelpText: "Search for mixins",
						Value:    new(bool),
						Uses:     cli.Mutex("endpoint", "varset", "flow", "all"),
					},
					{
						Name:     "flow",
						Aliases:  []string{"F"},
						HelpText: "Search for flows",
						Value:    new(bool),
						Uses:     cli.Mutex("endpoint", "varset", "mixin", "all"),
					},
					{
						Name:     "all",
						Aliases:  []string{"A"},
						HelpText: "Search for all items",
						Value:    new(bool),
						Uses:     cli.Mutex("endpoint", "varset", "mixin", "flow"),
					},
					{
						Name:     "list",
						Aliases:  []string{"l"},
						HelpText: "List the names and kinds of matching items",
						Value:    new(bool),
					},
					{
						Name:     "tree",
						Aliases:  []string{"T"},
						HelpText: "Display the output as a tree",
						Value:    new(bool),
					},
					{
						Name: "output",
						Uses: cli.Pipeline(
							marshal.SetOutput(),
							cli.Mutex("list"),
						),
					},
					{Uses: marshal.SetOutputArgument()},
				}...),
			),
		},
	),
		func(c *cli.Context) (*DescribeParams, error) {
			spec := c.Value("spec").(*model.ServiceSpec)
			return &DescribeParams{
				Spec:   spec,
				Kind:   describeItemKind(c, spec),
				Tags:   c.List("tags"),
				Method: c.String("method"),
				List:   c.Bool("list"),
				Tree:   c.Bool("tree"),
				Output: marshal.CodecProviderFromContext(c),
			}, nil
		},
	)
}

func describeItemKind(c *cli.Context, spec *model.ServiceSpec) model.ItemKind {
	switch {
	case c.Bool("all"):
		return model.ItemKindAll
	case c.Bool("varset"):
		return model.ItemKindVarSet
	case c.Bool("mixin"):
		return model.ItemKindMixin
	case c.Bool("flow"):
		return model.ItemKindFlow
	case c.Bool("endpoint"), c.Seen("method"):
		return model.ItemKindEndpoint
	case spec != nil && len(*spec) > 1:
		return model.ItemKindResource
	}
	return model.ItemKindService
}

func completeServices() cli.CompletionFunc {
	return func(cc *cli.Context) []cli.CompletionItem {
		mo := FromContext(cc).Model()
		names := make([]string, 0, len(mo.Services))
		for _, s := range mo.Services {
			names = append(names, s.Name)
		}
		return cli.ValueCompletion(names...).Complete(cc)
	}
}

func setDescription(c *cli.Context) error {
	return c.SetDescription(&description{c})
}

type description struct {
	ctx context.Context
}

func (d *description) String() string {
	var out bytes.Buffer
	DumpServices(d.ctx, &out)

	return out.String()
}

func DumpServices(ctx context.Context, out io.Writer) {
	mo := FromContext(ctx).Model()
	tab := ansiterm.NewTabWriter(out, 1, 8, 2, ' ', tabwriter.StripEscape)
	w := cli.NewWriter(tab)
	w.SetColorCapable(true)

	items := slices.Clone(mo.Services)
	slices.SortFunc(items, func(x, y *model.Service) int {
		return cmp.Compare(x.Name, y.Name)
	})

	w.WriteString("Services:")
	w.WriteString("\n")
	w.WriteString("\n")

	for _, service := range items {
		w.WriteString("      ")
		w.Bold(service.Name)
		w.WriteString("\t")

		w.WriteString(service.Title)
		w.WriteString("\n")
	}
	tab.Flush()
}

func exactOrUse[T any](useFactory func() bind.ActionBinder[T], paramsopt []T) bind.Binder[T] {
	switch len(paramsopt) {
	case 1:
		return bind.Exact(paramsopt[0])
	case 0:
		return useFactory()
	}
	panic("expected 0 or 1 arg")
}

func unwrap[T any](v T, _ any) T {
	return v
}

const defaultLoginExpires = 365 * 24 * time.Hour

type LoginParams struct {
	Spec    string
	Server  string
	Expires time.Duration
}

func useLoginParams() bind.ActionBinder[*LoginParams] {
	return newParams(cli.Pipeline(
		cli.Setup{
			Uses: cli.Pipeline(
				cli.AddArgs([]*cli.Arg{
					{
						Name:       "service",
						UsageText:  "SERVICE",
						HelpText:   "Service to log in to, optionally followed by a dot and the server",
						Value:      new(string),
						Completion: completeServices(),
					},
				}...),
				cli.AddFlags([]*cli.Flag{
					{
						Name:     "with-token",
						HelpText: "Read the token from stdin",
						Value:    new(bool),
					},
					{
						Name:      "expires",
						UsageText: "DURATION",
						HelpText:  "Duration until the login expires, which defaults to 1 year",
						Value:     new(defaultLoginExpires),
					},
				}...),
			),
		},
	),
		func(c *cli.Context) (*LoginParams, error) {
			text := c.String("service")
			if text == "" {
				return nil, &cli.ParseError{
					Code: cli.ExpectedArgument,
					Name: "service",
					Err:  errors.New("expected argument"),
				}
			}
			if !c.Bool("with-token") {
				return nil, fmt.Errorf("--with-token is required")
			}

			expires := c.Duration("expires")
			if expires <= 0 {
				return nil, fmt.Errorf("--expires must be a positive duration: %v", expires)
			}
			service := c.String("service")

			return &LoginParams{
				Expires: expires,
				Server:  loginServer(c, service),
				Spec:    c.String("service"),
			}, nil
		},
	)
}

// Login stores the login for a service and server
func Login(paramsopt ...*LoginParams) Action {
	params := exactOrUse(useLoginParams, paramsopt)
	return cli.Pipeline(
		cli.Prototype{
			Name:     "login",
			HelpText: "Store the login for a service, reading the token from stdin",
		},
		bind.Call3(login, bind.Context(), loginsBinder(), params),
	)
}

func login(c *cli.Context, p model.LoginProvider, params *LoginParams) error {
	// The spec is required, but this cannot be required by the arg itself
	// without also requiring it for --help
	name, server, err := resolveLoginSpec(c, params.Spec)
	if err != nil {
		return err
	}

	token, err := readToken(c)
	if err != nil {
		return err
	}

	expiresAt := time.Now().Add(params.Expires).UTC().Truncate(time.Second)
	return p.SaveLogin(&model.Login{
		Name:    name,
		Server:  server,
		Token:   token,
		Expires: &expiresAt,
	})
}

func resolveLoginSpec(c *cli.Context, text string) (name, server string, err error) {
	spec, err := model.ParseServiceSpec(text)
	if err != nil {
		return "", "", err
	}
	if len(spec) > 2 {
		return "", "", fmt.Errorf("expected SERVICE or SERVICE.SERVER: %q", text)
	}

	name = spec.ServiceName()
	if len(spec) == 2 {
		server = spec[1]
	}

	// Check the service and server exist so that a typo doesn't store a
	// login which is never used
	mo, err := FromContext(c).Load()
	if err != nil {
		return name, server, nil
	}
	svc, ok := mo.Service(name)
	if !ok {
		return "", "", fmt.Errorf("service not found: %q", name)
	}
	if server == "" {
		if len(svc.Servers) > 0 {
			server = svc.Servers[0].Name
		}
		return name, server, nil
	}
	if _, ok := svc.Server(server); !ok {
		return "", "", fmt.Errorf("no server %q defined for service %q", server, name)
	}
	return name, server, nil
}

// readToken reads the token from stdin, which must not be interactive
func readToken(c *cli.Context) (string, error) {
	if c.IsInteractive() {
		return "", fmt.Errorf("--with-token reads the token from stdin, which must not be interactive")
	}

	data, err := io.ReadAll(c.Stdin)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("no token was provided on stdin")
	}
	return token, nil
}
