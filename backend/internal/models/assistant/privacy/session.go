// Package privacy implements the per-turn in-memory anonymization session (TurnPrivacySession)
// and structured SQL restorer for the Database AI Assistant.
//
// Security invariants (PRD §5.6 / §5.7):
//  1. Before every model invocation (including generation, optimization, session compaction, retries,
//     and provider fallback), the server must convert real database names, schema names, table names,
//     column names, index names, SQL literals, and sensitive natural-language values into per-turn
//     anonymous tokens and distinguishable typed placeholders.
//  2. Comments are stripped at the lexical layer and added to the forbidden leak set; if credential text
//     or unredacted residue is detected, outbound requests fail closed immediately with 6003.
//  3. Anonymization mappings reside strictly in per-request server memory and are wiped by ZeroAndRelease
//     when the request completes; they are never persisted to the database, written to logs, or returned to the frontend.
package privacy

import (
	"regexp"
	"strings"
	"sync"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"github.com/acorndb/portcullis/backend/internal/models/review/fingerprint"
	revprivacy "github.com/acorndb/portcullis/backend/internal/models/review/privacy"
)

// ValueKind is the category of a distinguishable typed value placeholder (:val_<kind>_<n>).
type ValueKind string

const (
	ValString    ValueKind = "str"
	ValInt       ValueKind = "int"
	ValNum       ValueKind = "num"
	ValBool      ValueKind = "bool"
	ValTimestamp ValueKind = "ts"
	ValUUID      ValueKind = "uuid"
	ValJSON      ValueKind = "json"
	ValHex       ValueKind = "hex"
)

// BoundValue records the raw literal value and kind bound to a typed placeholder.
type BoundValue struct {
	Placeholder string
	Kind        ValueKind
	RawValue    string
}

// TurnPrivacySession is an in-memory anonymization session scoped to a single HTTP request lifecycle.
type TurnPrivacySession struct {
	mu       sync.Mutex
	released bool

	mapper *revprivacy.RunMapper

	valSeq     map[ValueKind]int
	valByKey   map[string]string     // kind + "\x00" + raw -> :val_<kind>_<n>
	valByToken map[string]BoundValue // :val_<kind>_<n> -> BoundValue

	// Authorized real object sets (lowercased key -> original name), used for natural-language recognition and restoration authorization checks.
	authSchemas map[string]string
	authTables  map[string]string            // lower(table) -> original table
	authColumns map[string]map[string]string // lower(table) -> lower(col) -> original col
	authAllCols map[string]string            // lower(col) -> original col
	authIndexes map[string]string            // lower(index) -> original index

	// Reverse token -> authorized ownership verification.
	allowedTokens map[string]revprivacy.IdentifierKind

	// Raw sensitive terms forbidden from appearing in any outbound model payload.
	forbidden []revprivacy.Forbidden
}

var (
	uuidLiteralRe      = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	timestampLiteralRe = regexp.MustCompile(`\b[0-9]{4}-[0-9]{2}-[0-9]{2}(?:[ T][0-9]{2}:[0-9]{2}(?::[0-9]{2})?(?:\.[0-9]+)?(?:Z|[+-][0-9]{2}:?[0-9]{2})?)?\b`)
	credentialLeakRe   = regexp.MustCompile(`(?i)\b(?:password|passwd|pwd|secret_key|api_key|access_key_secret|private_key)\s*[:=]\s*\S+|(?:postgres|postgresql|mysql)://[^\s]+:[^\s]+@`)
	quotedSingleRe     = regexp.MustCompile(`'([^'\r\n]{1,512})'`)
	quotedDoubleRe     = regexp.MustCompile(`"([^"\r\n]{1,512})"`)
	quotedChineseRe    = regexp.MustCompile("\u201c([^\u201d\\r\\n]{1,512})\u201d")
	kvValueRe          = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_]{0,63})[ \\t]*(?:=|\uff1a|:)[ \\t]*([^\\s,\uff0c\u3002\uff1b;\u3001()\uff08\uff09'\"\u201c\u201d\u300c\u300d:\uff1a/]{1,128})")
	standaloneNumRe    = regexp.MustCompile(`\b[0-9]{2,}(?:\.[0-9]+)?\b`)
	boundNumRe         = regexp.MustCompile(`\b(?:[0-9]+\.[0-9]+|[0-9]{2,}|[2-9])\b`)
)

// AnonymizeSQL lexically scans input SQL according to the target dialect, strips all comments,
// replaces identifiers and literals with per-turn anonymous tokens and distinguishable typed
// placeholders (:val_<kind>_<n>), and asserts zero leakage.
func (s *TurnPrivacySession) AnonymizeSQL(sqlText string, profile fingerprint.Profile) (string, error) {
	if err := s.ensureActive(); err != nil {
		return "", err
	}

	trimmed := strings.TrimSpace(sqlText)
	if trimmed == "" {
		return "", bizerr.AssistantAnonymizationFailed("empty_sql")
	}
	if err := profile.Validate(); err != nil {
		return "", bizerr.AssistantAnonymizationFailed("unsupported_dialect_profile")
	}
	lex, err := fingerprint.Tokenize([]byte(trimmed), profile.Flags())
	if err != nil || len(lex.Tokens) == 0 {
		return "", bizerr.AssistantAnonymizationFailed("sql_tokenize_failed")
	}

	s.mu.Lock()
	for _, c := range lex.Comments {
		if strings.TrimSpace(c) != "" {
			s.addForbiddenLocked(c, "comment")
		}
	}
	parts, err := s.anonymizeSQLTokensLocked(lex.Tokens)
	s.mu.Unlock()
	if err != nil {
		return "", err
	}

	anonSQL := strings.Join(parts, " ")
	if err := s.AssertZeroLeak(anonSQL); err != nil {
		return "", err
	}
	return anonSQL, nil
}

func (s *TurnPrivacySession) ensureActive() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.released {
		return bizerr.AssistantAnonymizationFailed("session_released")
	}
	return nil
}

func (s *TurnPrivacySession) anonymizeSQLTokensLocked(toks []fingerprint.Token) ([]string, error) {
	parts := make([]string, 0, len(toks))
	for i := 0; i < len(toks); i++ {
		if toks[i].IsPunct(";") {
			if i != len(toks)-1 {
				return nil, bizerr.AssistantAnonymizationFailed("multi_statement_forbidden")
			}
			continue
		}
		tok, err := s.anonymizeSQLTokenLocked(toks, i)
		if err != nil {
			return nil, err
		}
		parts = append(parts, tok)
	}
	return parts, nil
}

func (s *TurnPrivacySession) anonymizeSQLTokenLocked(toks []fingerprint.Token, idx int) (string, error) {
	t := toks[idx]
	switch t.Kind {
	case fingerprint.TokString, fingerprint.TokDollarString:
		vk := classifyStringValueKind(t.Text, t.Prefix)
		return s.registerValueLocked(vk, t.Text)
	case fingerprint.TokNumber:
		vk := classifyNumberValueKind(t.Text)
		return s.registerValueLocked(vk, t.Text)
	case fingerprint.TokParam:
		return s.registerValueLocked(ValString, t.Text)
	case fingerprint.TokQuotedIdent:
		return s.anonymizeIdentifierContextualLocked(t.Text, toks, idx)
	case fingerprint.TokWord:
		return s.anonymizeSQLWordTokenLocked(t, toks, idx)
	case fingerprint.TokPunct:
		return t.Text, nil
	default:
		return "", bizerr.AssistantAnonymizationFailed("unknown_token_kind")
	}
}

func (s *TurnPrivacySession) anonymizeSQLWordTokenLocked(t fingerprint.Token, toks []fingerprint.Token, idx int) (string, error) {
	low := strings.ToLower(t.Text)
	if low == "null" {
		return "NULL", nil
	}
	if low == "true" || low == "false" {
		return s.registerValueLocked(ValBool, low)
	}
	if isAlreadyAnonTokenOrPlaceholder(low) {
		return low, nil
	}
	if isSQLKeywordForAnon(low, toks, idx) {
		return strings.ToUpper(low), nil
	}
	return s.anonymizeIdentifierContextualLocked(t.Literal, toks, idx)
}

func (s *TurnPrivacySession) anonymizeText(text, credReason string, includeQuotesAndKV bool) (string, error) {
	if credentialLeakRe.MatchString(text) {
		return "", bizerr.AssistantAnonymizationFailed(credReason)
	}
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		return "", bizerr.AssistantAnonymizationFailed("session_released")
	}

	out := s.anonymizeTextLocked(text, includeQuotesAndKV)
	s.mu.Unlock()

	if err := s.AssertZeroLeak(out); err != nil {
		return "", err
	}
	return out, nil
}

func (s *TurnPrivacySession) anonymizeTextLocked(text string, includeQuotesAndKV bool) string {
	out := text

	// 1. UUIDs and timestamps
	out = uuidLiteralRe.ReplaceAllStringFunc(out, func(m string) string {
		ph, err := s.registerValueLocked(ValUUID, m)
		if err != nil {
			return m
		}
		return ph
	})
	out = timestampLiteralRe.ReplaceAllStringFunc(out, func(m string) string {
		ph, err := s.registerValueLocked(ValTimestamp, m)
		if err != nil {
			return m
		}
		return ph
	})

	noTablesRegistered := len(s.authTables) == 0 && len(s.authSchemas) == 0
	if includeQuotesAndKV {
		out = s.replaceQuotedAndKVLocked(out, noTablesRegistered)
	}

	// 4. Standalone numeric literals:
	//    - When no database tables/schemas are registered (platform_help), preserve public platform caps, error codes, and <=6-digit numbers.
	//    - When database objects are registered (sql_generate / sql_optimize), parameterize business numbers (including public platform caps/codes such as 100/200/500/1000 and single-digit decimals or 2..9 integers in user prompts) so generated SQL uses :val_int_n / :val_num_n without hitting 6004.
	out = s.replaceNumbersLocked(out, noTablesRegistered, includeQuotesAndKV)

	// 5. Replace registered Schema / Table / Column / Index names and bound literals appearing in natural language.
	return s.scrubRegisteredLocked(out)
}

func (s *TurnPrivacySession) replaceQuotedAndKVLocked(out string, noTablesRegistered bool) string {
	// 2. Single-quoted and double-quoted business values (mapped to object tokens if matching a registered object name, otherwise :val_str_n)
	replaceQuoted := func(inner string) string {
		return s.replaceQuotedInnerLocked(inner, noTablesRegistered)
	}
	out = quotedSingleRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := quotedSingleRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return replaceQuoted(sub[1])
	})
	out = quotedDoubleRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := quotedDoubleRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return replaceQuoted(sub[1])
	})
	out = quotedChineseRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := quotedChineseRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		if !noTablesRegistered {
			return replaceQuoted(sub[1])
		}
		return s.replaceChineseQuotedWithoutTablesLocked(sub[1], m)
	})

	// 3. key=value patterns in natural language
	return kvValueRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := kvValueRe.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		return s.replaceKVPatternLocked(m, sub[1], sub[2], noTablesRegistered)
	})
}

func (s *TurnPrivacySession) replaceQuotedInnerLocked(inner string, noTablesRegistered bool) string {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return inner
	}
	lowTrimmed := strings.ToLower(trimmed)
	if isAlreadyAnonTokenOrPlaceholder(lowTrimmed) || strings.Contains(lowTrimmed, ":val_") || (noTablesRegistered && isTrivialBooleanOrKeyword(lowTrimmed)) {
		return trimmed
	}
	if tok := s.lookupRegisteredObjectTokenLocked(trimmed); tok != "" {
		return tok
	}
	ph, err := s.registerValueLocked(ValString, trimmed)
	if err != nil {
		return inner
	}
	return ph
}

func (s *TurnPrivacySession) replaceChineseQuotedWithoutTablesLocked(inner, original string) string {
	trimmed := strings.TrimSpace(inner)
	if tok := s.lookupRegisteredObjectTokenLocked(trimmed); tok != "" {
		return tok
	}
	if ph, ok := s.valByKey[string(ValString)+"\x00"+trimmed]; ok {
		return ph
	}
	return original
}

func (s *TurnPrivacySession) replaceKVPatternLocked(m, lhs, rhs string, noTablesRegistered bool) string {
	lowLhs := strings.ToLower(lhs)
	lowRhs := strings.ToLower(rhs)
	if isAlreadyAnonTokenOrPlaceholder(lowLhs) || strings.HasPrefix(lowLhs, "val_") {
		return m
	}
	if isAlreadyAnonTokenOrPlaceholder(lowRhs) || strings.HasPrefix(lowRhs, "val_") || (noTablesRegistered && isTrivialBooleanOrKeyword(lowRhs)) || lowRhs == "true" || lowRhs == "false" || lowRhs == "null" || isSQLKeywordOrGeneric(lowRhs) {
		return m
	}
	if tok := s.lookupRegisteredObjectTokenLocked(rhs); tok != "" {
		return strings.Replace(m, rhs, tok, 1)
	}
	vk := ValString
	if isDigitsOnly(rhs) {
		vk = ValInt
	} else if isDecimalNumber(rhs) {
		vk = ValNum
	}
	ph, err := s.registerValueLocked(vk, rhs)
	if err != nil {
		return m
	}
	lhsAnon := lhs
	if tok := s.lookupRegisteredObjectTokenLocked(lhs); tok != "" {
		lhsAnon = tok
	}
	return lhsAnon + " = " + ph
}

func (s *TurnPrivacySession) replaceNumbersLocked(out string, noTablesRegistered, includeQuotesAndKV bool) string {
	if noTablesRegistered {
		return standaloneNumRe.ReplaceAllStringFunc(out, func(m string) string {
			if isPublicPlatformCapOrCode(m) || len(m) <= 6 {
				return m
			}
			vk := classifyNumberValueKind(m)
			ph, err := s.registerValueLocked(vk, m)
			if err != nil {
				return m
			}
			return ph
		})
	}
	numRe := standaloneNumRe
	if includeQuotesAndKV {
		numRe = boundNumRe
	}
	return replaceNumbersWithPlaceholders(out, numRe, func(m string, start, end int) (string, bool) {
		if isVersionOrListMarkerNumber(out, start, end) {
			return m, false
		}
		vk := classifyNumberValueKind(m)
		ph, err := s.registerValueLocked(vk, m)
		if err != nil {
			return m, false
		}
		return ph, true
	})
}

var singleAsciiCompTokenRe = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*|[0-9]+(?:\.[0-9]+)?)$`)

var anonTokenOrPhRe = regexp.MustCompile(`^(?:` + revprivacy.AnonTokenBodyPattern + `|:val_[a-z]+_[0-9]+)$`)

var textRestoreTokenRe = regexp.MustCompile(`(?i):val_(?:str|int|num|bool|ts|uuid|json|hex)_[0-9]+|\b` + revprivacy.AnonTokenBodyPattern + `\b`)
