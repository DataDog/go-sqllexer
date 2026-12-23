// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import "strings"

func (m *metadataState) inFromList() bool {
	return m.parenDepth < 64 && m.fromMask&(1<<uint(m.parenDepth)) != 0
}

func (m *metadataState) startFromList() {
	if m.dbms == DBMSSQLServer && m.parenDepth < 64 {
		m.fromMask |= 1 << uint(m.parenDepth)
		m.fromJustStarted = true
	}
}

func (m *metadataState) endFromList() {
	if m.parenDepth < 64 {
		m.fromMask &= 1<<uint(m.parenDepth) - 1
	}
}

func isFromListTerminator(value string) bool {
	if value == "" {
		return false
	}
	switch value[0] | 0x20 {
	case 'w':
		return len(value) == 5 && (strings.EqualFold(value, "WHERE") || strings.EqualFold(value, "WHILE")) ||
			len(value) == 6 && strings.EqualFold(value, "WINDOW")
	case 'g':
		return len(value) == 5 && strings.EqualFold(value, "GROUP") || len(value) == 2 && strings.EqualFold(value, "GO")
	case 'o':
		return len(value) == 5 && strings.EqualFold(value, "ORDER") || len(value) == 6 && strings.EqualFold(value, "OPTION") ||
			len(value) == 4 && strings.EqualFold(value, "OPEN")
	case 'b':
		return len(value) == 6 && strings.EqualFold(value, "BACKUP")
	case 'c':
		return len(value) == 5 && strings.EqualFold(value, "CLOSE")
	case 'h':
		return len(value) == 6 && strings.EqualFold(value, "HAVING")
	case 'u':
		return len(value) == 5 && strings.EqualFold(value, "UNION")
	case 'f':
		return len(value) == 3 && strings.EqualFold(value, "FOR")
	case 's':
		return len(value) == 3 && strings.EqualFold(value, "SET")
	case 'e':
		return len(value) == 3 && strings.EqualFold(value, "END") || len(value) == 4 && strings.EqualFold(value, "ELSE") ||
			len(value) == 6 && (strings.EqualFold(value, "EXCEPT") || strings.EqualFold(value, "ENABLE"))
	case 'i':
		return len(value) == 2 && strings.EqualFold(value, "IF") || len(value) == 9 && strings.EqualFold(value, "INTERSECT")
	case 'p':
		return len(value) == 5 && strings.EqualFold(value, "PRINT")
	case 'r':
		return len(value) == 6 && strings.EqualFold(value, "RETURN") || len(value) == 7 && strings.EqualFold(value, "RESTORE")
	case 'd':
		return len(value) == 7 && (strings.EqualFold(value, "DECLARE") || strings.EqualFold(value, "DISABLE")) ||
			len(value) == 10 && strings.EqualFold(value, "DEALLOCATE")
	}
	return false
}

func isJoinLikeCommand(value string) bool {
	switch len(value) {
	case 4:
		return strings.EqualFold(value, "JOIN")
	case 5:
		return strings.EqualFold(value, "CLONE")
	case 13:
		return strings.EqualFold(value, "STRAIGHT_JOIN")
	}
	return false
}

func (m *metadataState) fromListStep(token *Token) {
	if m.fromJustStarted {
		m.fromJustStarted = false
		switch token.Type {
		case IDENT, QUOTED_IDENT, FUNCTION:
		case PUNCTUATION:
			if token.Value != "(" {
				m.endFromList()
			}
		default:
			m.endFromList()
		}
	}
	if m.fromWithPending {
		m.fromWithPending = false
		if token.Type != PUNCTUATION || token.Value != "(" {
			m.endFromList()
		}
	}
	switch token.Type {
	case PUNCTUATION:
		if token.Value == ")" {
			m.endFromList()
		}
	case COMMAND:
		if !isJoinLikeCommand(token.Value) {
			m.endFromList()
		}
	case IDENT, KEYWORD:
		if isFromListTerminator(token.Value) {
			m.endFromList()
		}
	case CTE_INDICATOR:
		if m.inFromList() {
			m.fromWithPending = true
		}
	}
}
