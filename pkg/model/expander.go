// Copyright 2026 The Pastiche Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package model

import (
	"net/url"
	"reflect"
	"strings"

	e "github.com/Carbonfrost/joe-cli/extensions/expr/expander"
	"github.com/Carbonfrost/pastiche/pkg/internal/log"
)

// expanderScope provides what expressions within a request can refer to.  The
// headers, query, auth, links, and body of the request all use the same
// expander so that they stay consistent with each other.
type expanderScope struct {
	vars    map[string]any
	model   *Model
	context *VarSet
	logins  LoginProvider
	server  string
	secrets []*Secret
}

const maxVarDepth = 16

func (s *expanderScope) expander(form url.Values) Expander {
	if s == nil {
		s = &expanderScope{}
	}

	var (
		self  Expander
		depth int
	)
	expandValues := func(inner Expander) Expander {
		return e.Func(func(k string) any {
			v := inner.Expand(k)
			if v == nil {
				return nil
			}
			if depth >= maxVarDepth {
				log.Warnf("warning: var %q is too deeply nested or refers to itself", k)
				return v
			}
			depth++
			defer func() { depth-- }()
			return expandObject(v, self)
		})
	}

	self = e.Compose(
		e.Prefix("env", e.Env()),
		e.Prefix("secret", newSecretExpander(s.secrets)),
		e.Prefix("context", expandValues(contextExpander(s.context))),
		e.Prefix("login", newLoginExpander(s.logins, s.server)),
		e.Prefix("var", expandValues(varExpander(s.vars, s.model))),
		e.Prefix("form", expandURLValues(form)),
		expandURLValues(form),
		expandValues(dig(s.vars)),
	)
	return self
}

func contextExpander(vs *VarSet) Expander {
	if vs == nil {
		return e.Nil
	}
	return dig(vs.Vars)
}

func varExpander(vars map[string]any, mo *Model) Expander {
	base := dig(vars)
	if mo == nil {
		return base
	}
	return e.Func(func(k string) any {
		name, path, ok := strings.Cut(k, ".")

		// Look for qualified names (as in var.@example/customers.loyal.id)
		if ok && strings.HasPrefix(name, "@") {
			if vs, ok := mo.VarSet(name); ok {
				return dig(vs.Vars).Expand(path)
			}
			return nil
		}
		return base.Expand(k)
	})
}

func dig(v any) Expander {
	if v == nil {
		return e.Nil
	}
	exact := exactKey(v)
	digger := e.Dig(v)
	return e.Func(func(k string) any {
		if res := exact(k); res != nil {
			return res
		}
		// TODO joe-cli@futures does this unwrapping for us.
		// Workaround reflect.Value being returned by dig which encodes as {} in JSON
		return unwrapReflect(digger.Expand(k))
	})
}

func exactKey(v any) func(string) any {
	switch m := v.(type) {
	case map[string]any:
		return e.Map(m).Expand
	case map[string]map[string]any:
		return func(k string) any {
			if res, ok := m[k]; ok {
				return res
			}
			return nil
		}
	}
	return func(string) any { return nil }
}

func unwrapReflect(v any) any {
	rv, ok := v.(reflect.Value)
	if !ok {
		return v
	}
	if !rv.IsValid() || !rv.CanInterface() {
		return nil
	}
	return rv.Interface()
}
