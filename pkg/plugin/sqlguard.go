package plugin

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// sqlguard validates that a statement is a single read-only SELECT/WITH query.
// It uses a small state machine instead of a prefix check so that keywords
// hidden behind comments, string literals or quoted identifiers are handled
// correctly.

var errEmptyQuery = errors.New("query is empty")

// deniedKeywords are statement keywords that must never appear as a bare
// token anywhere in the query. Because tokens include underscores and digits,
// identifiers such as LAST_UPDATE or DELETED_FLAG are not affected.
// UPDATE also covers "SELECT ... FOR UPDATE" row locking.
var deniedKeywords = map[string]struct{}{
	"insert": {}, "update": {}, "delete": {}, "merge": {},
	"alter": {}, "drop": {}, "create": {}, "truncate": {},
	"grant": {}, "revoke": {}, "begin": {}, "declare": {},
	"call": {}, "exec": {}, "execute": {}, "commit": {},
	"rollback": {}, "savepoint": {}, "lock": {}, "rename": {},
	"purge": {}, "audit": {}, "noaudit": {}, "shutdown": {},
	"comment": {},
}

// validateReadOnly returns an error unless sqlText is a single SELECT or WITH
// statement with no DML/DDL/PLSQL keywords and no statement separators.
func validateReadOnly(sqlText string) error {
	var (
		firstToken   string
		inSingle     bool // '...' string literal
		inDouble     bool // "..." quoted identifier
		inLineCmt    bool // -- comment
		inBlockCmt   bool // /* comment */
		token        strings.Builder
		sawSomething bool
	)

	runes := []rune(sqlText)
	n := len(runes)

	flush := func() error {
		if token.Len() == 0 {
			return nil
		}
		word := strings.ToLower(token.String())
		token.Reset()
		if firstToken == "" {
			firstToken = word
			if word != "select" && word != "with" {
				return fmt.Errorf("only SELECT and WITH queries are allowed (query starts with %q)", strings.ToUpper(word))
			}
			return nil
		}
		if _, denied := deniedKeywords[word]; denied {
			return fmt.Errorf("keyword %q is not allowed: this datasource is read-only", strings.ToUpper(word))
		}
		return nil
	}

	for i := 0; i < n; i++ {
		c := runes[i]

		switch {
		case inLineCmt:
			if c == '\n' {
				inLineCmt = false
			}
			continue
		case inBlockCmt:
			if c == '*' && i+1 < n && runes[i+1] == '/' {
				inBlockCmt = false
				i++
			}
			continue
		case inSingle:
			if c == '\'' {
				// '' is an escaped quote inside the literal
				if i+1 < n && runes[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
			continue
		case inDouble:
			if c == '"' {
				inDouble = false
			}
			continue
		}

		// normal state
		switch {
		case c == '-' && i+1 < n && runes[i+1] == '-':
			if err := flush(); err != nil {
				return err
			}
			inLineCmt = true
			i++
		case c == '/' && i+1 < n && runes[i+1] == '*':
			if err := flush(); err != nil {
				return err
			}
			inBlockCmt = true
			i++
		case c == '\'':
			if err := flush(); err != nil {
				return err
			}
			inSingle = true
			sawSomething = true
		case c == '"':
			if err := flush(); err != nil {
				return err
			}
			inDouble = true
			sawSomething = true
		case c == ';':
			return errors.New("';' is not allowed: multiple statements are not supported")
		case unicode.IsLetter(c) || c == '_' || (token.Len() > 0 && (unicode.IsDigit(c) || c == '$' || c == '#')):
			token.WriteRune(c)
			sawSomething = true
		default:
			if err := flush(); err != nil {
				return err
			}
			if !unicode.IsSpace(c) {
				sawSomething = true
			}
		}
	}

	if inBlockCmt {
		return errors.New("unterminated block comment in query")
	}
	if inSingle {
		return errors.New("unterminated string literal in query")
	}
	if err := flush(); err != nil {
		return err
	}
	if !sawSomething || firstToken == "" {
		return errEmptyQuery
	}
	return nil
}

// containsRowLimitClause reports whether the query already limits its result
// set with FETCH FIRST/NEXT or ROWNUM. Comments and string literals are
// ignored. Used to decide whether the query must be wrapped with an outer
// row limit.
func containsRowLimitClause(sqlText string) bool {
	tokens := tokenizeWords(sqlText)
	for i, t := range tokens {
		if t == "rownum" {
			return true
		}
		if (t == "fetch") && i+1 < len(tokens) && (tokens[i+1] == "first" || tokens[i+1] == "next") {
			return true
		}
	}
	return false
}

// tokenizeWords extracts lowercase word tokens outside comments, string
// literals and quoted identifiers.
func tokenizeWords(sqlText string) []string {
	var (
		tokens     []string
		inSingle   bool
		inDouble   bool
		inLineCmt  bool
		inBlockCmt bool
		token      strings.Builder
	)
	runes := []rune(sqlText)
	n := len(runes)
	flush := func() {
		if token.Len() > 0 {
			tokens = append(tokens, strings.ToLower(token.String()))
			token.Reset()
		}
	}
	for i := 0; i < n; i++ {
		c := runes[i]
		switch {
		case inLineCmt:
			if c == '\n' {
				inLineCmt = false
			}
		case inBlockCmt:
			if c == '*' && i+1 < n && runes[i+1] == '/' {
				inBlockCmt = false
				i++
			}
		case inSingle:
			if c == '\'' {
				if i+1 < n && runes[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			}
		case c == '-' && i+1 < n && runes[i+1] == '-':
			flush()
			inLineCmt = true
			i++
		case c == '/' && i+1 < n && runes[i+1] == '*':
			flush()
			inBlockCmt = true
			i++
		case c == '\'':
			flush()
			inSingle = true
		case c == '"':
			flush()
			inDouble = true
		case unicode.IsLetter(c) || c == '_' || (token.Len() > 0 && (unicode.IsDigit(c) || c == '$' || c == '#')):
			token.WriteRune(c)
		default:
			flush()
		}
	}
	flush()
	return tokens
}
