// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import "strings"

type dmlTargetState uint8

const (
	dmlNone dmlTargetState = iota
	dmlExpectTarget
	dmlAwaitTop
	dmlTopParen
	dmlTopBody
	dmlPendingTarget
)

const (
	dmlCmdInsert uint8 = iota + 1
	dmlCmdDelete
	dmlCmdMerge
	dmlCmdUpdate
)

var dmlExcludedPredecessors = [...]string{
	",", "ON", "OF", "FOR", "THEN", "DENY", "AFTER", "GRANT", "BEFORE", "REVOKE", "INSTEAD",
}

var dmlTargetStoplist = [...]string{
	"TO", "ON", "OF", "GO", "FOR", "END", "ELSE", "WHEN", "WHERE", "OUTPUT", "OPTION",
}

func dmlExcludedPredecessor(last *LastValueToken) bool {
	if last == nil {
		return false
	}
	for _, v := range dmlExcludedPredecessors {
		if strings.EqualFold(last.Value, v) {
			return true
		}
	}
	return false
}

func dmlTargetAllowed(name string, quoted, isFunc bool) bool {
	if name == "" {
		return false
	}
	if !quoted {
		if name[0] == '#' {
			return false
		}
		for _, v := range dmlTargetStoplist {
			if strings.EqualFold(name, v) {
				return false
			}
		}
	}
	if isFunc {
		seg := name[strings.LastIndexByte(name, '.')+1:]
		if len(seg) >= 4 && strings.EqualFold(seg[:4], "OPEN") {
			return false
		}
	}
	return true
}

func (m *metadataState) dmlEnter(token *Token, last *LastValueToken) {
	if !m.mssqlDML || m.dml == dmlTopBody {
		return
	}
	var cmd uint8
	switch len(token.Value) {
	case 5:
		if strings.EqualFold(token.Value, "MERGE") {
			cmd = dmlCmdMerge
		}
	case 6:
		switch {
		case strings.EqualFold(token.Value, "INSERT"):
			cmd = dmlCmdInsert
		case strings.EqualFold(token.Value, "DELETE"):
			cmd = dmlCmdDelete
		case strings.EqualFold(token.Value, "UPDATE"):
			cmd = dmlCmdUpdate
		}
	}
	if cmd == 0 {
		return
	}
	m.dmlCmd = cmd
	m.dmlTopSeen = false
	m.dmlPercentOK = false
	if cmd == dmlCmdUpdate {
		if m.flags&metaPrevTableIndicator != 0 {
			m.dml = dmlAwaitTop
			m.flags |= metaDMLActive
		}
		return
	}
	if m.stmtFlags&stmtInRevoke != 0 || dmlExcludedPredecessor(last) {
		return
	}
	m.dml = dmlExpectTarget
	m.flags |= metaDMLActive
}

func (m *metadataState) commitDMLTable(name string, meta *metadataSet, sm *StatementMetadata) {
	if !m.isCTE(name) {
		meta.addMetadata(name, meta.tablesSet, &sm.Tables)
	}
}

func (m *metadataState) flushPendingDML(meta *metadataSet, sm *StatementMetadata) {
	if m.dml == dmlPendingTarget {
		m.commitDMLTable(m.pendingDMLTarget, meta, sm)
	}
	m.dml = dmlNone
	m.pendingDMLTarget = ""
}

func isTerminatorForUpdateTarget(token *Token) bool {
	if token.Type == PUNCTUATION {
		return token.Value == ";"
	}
	return len(token.Value) == 5 && strings.EqualFold(token.Value, "WHERE")
}

func isTopKeyword(token *Token) bool {
	return token.Type == KEYWORD && len(token.Value) == 3 && strings.EqualFold(token.Value, "TOP")
}
func (m *metadataState) dmlStep(token *Token, tokenVal string, quoted bool, meta *metadataSet, sm *StatementMetadata) bool {
	switch m.dml {
	case dmlPendingTarget:
		if len(token.Value) == 4 && token.Type == KEYWORD && strings.EqualFold(token.Value, "FROM") {
			m.pendingDMLTarget = ""
			m.dml = dmlNone
		} else if m.dmlCmd == dmlCmdDelete || token.Type == COMMAND || isTerminatorForUpdateTarget(token) {
			m.commitDMLTable(m.pendingDMLTarget, meta, sm)
			m.pendingDMLTarget = ""
			m.dml = dmlNone
		}
	case dmlAwaitTop:
		if isTopKeyword(token) {
			m.dml = dmlTopParen
			m.dmlTopSeen = true
			m.dmlTopDepth = m.parenDepth
		} else {
			m.dml = dmlNone
		}
	case dmlTopParen:
		if token.Type == PUNCTUATION && token.Value == "(" {
			m.dml = dmlTopBody
		} else {
			m.dml = dmlNone
		}
	case dmlTopBody:
		if token.Type == PUNCTUATION && token.Value == ")" && m.parenDepth == m.dmlTopDepth+1 {
			m.dml = dmlExpectTarget
			m.dmlPercentOK = true
		}
	case dmlExpectTarget:
		percentOK := m.dmlPercentOK
		m.dmlPercentOK = false
		switch token.Type {
		case KEYWORD:
			if isTopKeyword(token) && !m.dmlTopSeen {
				m.dml = dmlTopParen
				m.dmlTopSeen = true
				m.dmlTopDepth = m.parenDepth
				return false
			}
			m.dml = dmlNone
		case IDENT, QUOTED_IDENT, FUNCTION:
			if percentOK && !quoted && token.Type == IDENT && len(tokenVal) == 7 && strings.EqualFold(tokenVal, "PERCENT") {
				m.dmlPercentOK = false
				return true
			}
			isFunc := token.Type == FUNCTION
			if (isFunc && m.dmlCmd != dmlCmdInsert) || !dmlTargetAllowed(tokenVal, quoted, isFunc) {
				m.dml = dmlNone
				return false
			}
			if m.dmlCmd == dmlCmdDelete || m.dmlCmd == dmlCmdUpdate {
				m.pendingDMLTarget = tokenVal
				m.dml = dmlPendingTarget
				return false
			}
			m.commitDMLTable(tokenVal, meta, sm)
			m.dml = dmlNone
		default:
			m.dml = dmlNone
		}
	}
	return false
}
