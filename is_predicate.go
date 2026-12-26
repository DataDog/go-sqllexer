// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

type isPredicateState uint8

const (
	noISPredicate isPredicateState = iota
	afterIS
	afterISNot
)

// isPredicateContext follows only the keyword sequence of a PostgreSQL IS
// predicate. Whitespace and comments do not interrupt the sequence.
type isPredicateContext struct {
	state isPredicateState
}

func (c *isPredicateContext) keep(token *Token) bool {
	if c.state == noISPredicate && token.Type != KEYWORD {
		return false
	}
	return c.advance(token)
}

func (c *isPredicateContext) advance(token *Token) bool {
	switch token.Type {
	case SPACE, COMMENT, MULTILINE_COMMENT:
		return false
	case KEYWORD:
		// The lexer classifies SQL keywords from ASCII letters.
		value := token.Value
		if len(value) == 2 && value[0]|0x20 == 'i' && value[1]|0x20 == 's' {
			c.state = afterIS
			return false
		}
		if c.state == afterIS && len(value) == 3 && value[0]|0x20 == 'n' && value[1]|0x20 == 'o' && value[2]|0x20 == 't' {
			c.state = afterISNot
			return false
		}
	case BOOLEAN, NULL:
		keep := c.state == afterIS || c.state == afterISNot
		c.state = noISPredicate
		if keep {
			canonicalizeISLiteral(token)
		}
		return keep
	}

	c.state = noISPredicate
	return false
}

func canonicalizeISLiteral(token *Token) {
	switch token.Type {
	case BOOLEAN:
		if token.Value[0]|0x20 == 't' {
			token.Value = "TRUE"
		} else {
			token.Value = "FALSE"
		}
	case NULL:
		token.Value = "NULL"
	}
}
