// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"strings"
)

type obfuscatorConfig struct {
	DollarQuotedFunc           bool `json:"dollar_quoted_func"`
	ReplaceDigits              bool `json:"replace_digits"`
	ReplacePositionalParameter bool `json:"replace_positional_parameter"`
	ReplaceBoolean             bool `json:"replace_boolean"`
	ReplaceNull                bool `json:"replace_null"`
	KeepISPredicate            bool `json:"keep_is_predicate"`
	KeepJsonPath               bool `json:"keep_json_path"` // by default, we replace json path with placeholder
	ReplaceBindParameter       bool `json:"replace_bind_parameter"`
}

type obfuscatorOption func(*obfuscatorConfig)

var (
	optReplaceDigitsTrue               = func(c *obfuscatorConfig) { c.ReplaceDigits = true }
	optReplaceDigitsFalse              = func(c *obfuscatorConfig) { c.ReplaceDigits = false }
	optReplacePositionalParameterTrue  = func(c *obfuscatorConfig) { c.ReplacePositionalParameter = true }
	optReplacePositionalParameterFalse = func(c *obfuscatorConfig) { c.ReplacePositionalParameter = false }
	optReplaceBooleanTrue              = func(c *obfuscatorConfig) { c.ReplaceBoolean = true }
	optReplaceBooleanFalse             = func(c *obfuscatorConfig) { c.ReplaceBoolean = false }
	optReplaceNullTrue                 = func(c *obfuscatorConfig) { c.ReplaceNull = true }
	optReplaceNullFalse                = func(c *obfuscatorConfig) { c.ReplaceNull = false }
	optKeepISPredicateTrue             = func(c *obfuscatorConfig) { c.KeepISPredicate = true }
	optKeepISPredicateFalse            = func(c *obfuscatorConfig) { c.KeepISPredicate = false }
	optDollarQuotedFuncTrue            = func(c *obfuscatorConfig) { c.DollarQuotedFunc = true }
	optDollarQuotedFuncFalse           = func(c *obfuscatorConfig) { c.DollarQuotedFunc = false }
	optKeepJsonPathTrue                = func(c *obfuscatorConfig) { c.KeepJsonPath = true }
	optKeepJsonPathFalse               = func(c *obfuscatorConfig) { c.KeepJsonPath = false }
	optReplaceBindParameterTrue        = func(c *obfuscatorConfig) { c.ReplaceBindParameter = true }
	optReplaceBindParameterFalse       = func(c *obfuscatorConfig) { c.ReplaceBindParameter = false }
)

func WithReplaceDigits(replaceDigits bool) obfuscatorOption {
	if replaceDigits {
		return optReplaceDigitsTrue
	}
	return optReplaceDigitsFalse
}

func WithReplacePositionalParameter(replacePositionalParameter bool) obfuscatorOption {
	if replacePositionalParameter {
		return optReplacePositionalParameterTrue
	}
	return optReplacePositionalParameterFalse
}

func WithReplaceBoolean(replaceBoolean bool) obfuscatorOption {
	if replaceBoolean {
		return optReplaceBooleanTrue
	}
	return optReplaceBooleanFalse
}

func WithReplaceNull(replaceNull bool) obfuscatorOption {
	if replaceNull {
		return optReplaceNullTrue
	}
	return optReplaceNullFalse
}

// WithKeepISPredicate preserves PostgreSQL TRUE, FALSE, and NULL after IS or IS NOT.
// The option is disabled by default and does not change other literal handling.
func WithKeepISPredicate(keepISPredicate bool) obfuscatorOption {
	if keepISPredicate {
		return optKeepISPredicateTrue
	}
	return optKeepISPredicateFalse
}

func WithDollarQuotedFunc(dollarQuotedFunc bool) obfuscatorOption {
	if dollarQuotedFunc {
		return optDollarQuotedFuncTrue
	}
	return optDollarQuotedFuncFalse
}

func WithKeepJsonPath(keepJsonPath bool) obfuscatorOption {
	if keepJsonPath {
		return optKeepJsonPathTrue
	}
	return optKeepJsonPathFalse
}

func WithReplaceBindParameter(replaceBindParameter bool) obfuscatorOption {
	if replaceBindParameter {
		return optReplaceBindParameterTrue
	}
	return optReplaceBindParameterFalse
}

type Obfuscator struct {
	config obfuscatorConfig
}

func NewObfuscator(opts ...obfuscatorOption) *Obfuscator {
	obfuscator := &Obfuscator{}

	for _, opt := range opts {
		opt(&obfuscator.config)
	}

	return obfuscator
}

const (
	StringPlaceholder = "?"
	NumberPlaceholder = "?"
)

// Obfuscate takes an input SQL string and returns an obfuscated SQL string.
// The obfuscator replaces all literal values with a single placeholder
func (o *Obfuscator) Obfuscate(input string, lexerOpts ...lexerOption) string {
	var obfuscatedSQL strings.Builder
	obfuscatedSQL.Grow(len(input))

	var lexer Lexer
	initLexer(&lexer, input, lexerOpts)

	var lastValueToken *LastValueToken
	var ec extractContext
	var predicate isPredicateContext
	keepISPredicate := o.config.KeepISPredicate && lexer.config.DBMS == DBMSPostgres

	for {
		token := lexer.Scan()
		if token.Type == EOF {
			break
		}
		if !keepISPredicate || !predicate.keep(token) {
			o.ObfuscateTokenValue(token, lastValueToken, lexerOpts...)
		}
		ec.maybeReplaceExtractField(token)

		obfuscatedSQL.WriteString(token.Value)
		if isValueToken(token) {
			lastValueToken = token.getLastValueToken()
		}
		ec.update(token)
	}

	return shrinkBuilderString(&obfuscatedSQL, strings.TrimSpace(obfuscatedSQL.String()))
}

func (o *Obfuscator) ObfuscateTokenValue(token *Token, lastValueToken *LastValueToken, lexerOpts ...lexerOption) {
	switch token.Type {
	case NUMBER:
		if o.config.KeepJsonPath && lastValueToken != nil && lastValueToken.Type == JSON_OP {
			break
		}
		token.Value = NumberPlaceholder
	case DOLLAR_QUOTED_FUNCTION:
		if o.config.DollarQuotedFunc {
			// obfuscate the content of dollar quoted function
			quotedFunc := token.Value[6 : len(token.Value)-6] // remove the $func$ prefix and suffix
			var obfuscatedDollarQuotedFunc strings.Builder
			obfuscatedDollarQuotedFunc.Grow(len(quotedFunc) + 12)
			obfuscatedDollarQuotedFunc.WriteString("$func$")
			obfuscatedDollarQuotedFunc.WriteString(o.Obfuscate(quotedFunc, lexerOpts...))
			obfuscatedDollarQuotedFunc.WriteString("$func$")
			token.Value = obfuscatedDollarQuotedFunc.String()
			break
		}
		token.Value = StringPlaceholder
	case STRING, INCOMPLETE_STRING, DOLLAR_QUOTED_STRING:
		if o.config.KeepJsonPath && lastValueToken != nil && lastValueToken.Type == JSON_OP {
			break
		}
		token.Value = StringPlaceholder
	case POSITIONAL_PARAMETER:
		if o.config.ReplacePositionalParameter {
			token.Value = StringPlaceholder
		}
	case BIND_PARAMETER:
		if o.config.ReplaceBindParameter {
			token.Value = StringPlaceholder
		}
	case BOOLEAN:
		if o.config.ReplaceBoolean {
			token.Value = StringPlaceholder
		}
	case NULL:
		if o.config.ReplaceNull {
			token.Value = StringPlaceholder
		}
	case IDENT, QUOTED_IDENT:
		if o.config.ReplaceDigits && token.hasDigits {
			token.Value = replaceDigits(token, NumberPlaceholder)
		}
	}
}
