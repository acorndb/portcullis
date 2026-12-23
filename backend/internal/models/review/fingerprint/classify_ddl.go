package fingerprint

import (
	"github.com/acorndb/portcullis/backend/internal/models/review/privacy"
)

// parseTableElement parses a single column definition / constraint / index definition.
func (w *walker) parseTableElement() bool {
	switch {
	case w.atWord("primary"):
		return w.parsePrimaryKeyElement("")
	case w.atWord("unique"):
		w.pos++
		w.skipIf("key", "index")
		return w.parseIndexTail(w.parseIndexElementName(privacy.KindIndex))
	case w.atWord("key", "index", "fulltext", "spatial"):
		w.pos++
		return w.parseIndexTail(w.parseIndexElementName(privacy.KindIndex))
	case w.atWord("foreign"):
		return w.parseForeignElement()
	case w.atWord("constraint"):
		return w.parseConstraintElement()
	case w.atWord("check"):
		w.pos++
		return w.parseParenExpr()
	case w.atWord("like"): // CREATE TABLE x (LIKE y ...)
		return w.parseLikeTableElement()
	default:
		return w.parseColumnDefinition()
	}
}

func (w *walker) parsePrimaryKeyElement(name string) bool {
	w.pos++
	if !w.atWord("key") {
		return false
	}
	w.pos++
	return w.parseIndexTail(name)
}

func (w *walker) parseIndexElementName(kind privacy.IdentifierKind) string {
	name := ""
	if w.isIdentLike() && !w.atPunct("(") {
		name = mustName(*w.cur())
		w.markRoleWithRelation(kind, name, RelationDefine)
		w.pos++
	}
	return name
}

func (w *walker) parseForeignElement() bool {
	w.pos++
	if !w.atWord("key") {
		return false
	}
	w.pos++
	name := w.parseIndexElementName(privacy.KindConstraint)
	if !w.parseIndexTail(name) {
		return false
	}
	return w.parseReferencesClause()
}

func (w *walker) parseConstraintElement() bool {
	w.pos++
	name := ""
	if w.isIdentLike() {
		name = mustName(*w.cur())
		w.markRoleWithRelation(privacy.KindConstraint, name, RelationDefine)
		w.pos++
	}
	switch {
	case w.atWord("primary"):
		return w.parsePrimaryKeyElement(name)
	case w.atWord("unique"):
		w.pos++
		w.skipIf("key", "index")
		w.parseIndexElementName(privacy.KindIndex)
		return w.parseIndexTail(name)
	case w.atWord("foreign"):
		w.pos++
		if !w.atWord("key") {
			return false
		}
		w.pos++
		w.parseIndexElementName(privacy.KindConstraint)
		if !w.parseIndexTail(name) {
			return false
		}
		return w.parseReferencesClause()
	case w.atWord("check"):
		return w.parseConstraintCheck()
	case w.atWord("exclude"):
		return w.parseConstraintExclude()
	default:
		return false
	}
}

func (w *walker) parseConstraintCheck() bool {
	w.pos++
	if !w.parseParenExpr() {
		return false
	}
	w.skipIf("no")
	if w.atWord("inherit") {
		w.pos++
	}
	return true
}

func (w *walker) parseConstraintExclude() bool {
	w.pos++
	w.skipIf("using")
	if w.isIdentLike() {
		w.pos++
	}
	return w.parseParenExpr()
}

func (w *walker) parseLikeTableElement() bool {
	w.pos++
	ok := true
	w.withRelations(RelationReference, RelationReference, func() {
		ok = w.parseTableRef(false)
	})
	if !ok {
		return false
	}
	w.skipIf("including", "excluding")
	for w.isIdentLike() || w.atWord("all") {
		w.pos++
		break
	}
	return true
}

// parseIndexTail parses ( col [len] [asc|desc] , ... ) [USING method] and PG INCLUDE clauses.
func (w *walker) parseIndexTail(name string) bool {
	if !w.atPunct("(") {
		return false
	}
	w.pos++
	oldColumnRelation := w.columnRelation
	w.columnRelation = RelationReference
	defer func() { w.columnRelation = oldColumnRelation }()
	if !w.parseIndexColumns() {
		return false
	}
	if !w.consumeClose() {
		return false
	}
	return w.parseIndexModifiers()
}

func (w *walker) parseIndexColumns() bool {
	for !w.atPunct(")") {
		if w.eof() {
			return false
		}
		if w.atPunct("(") {
			// A key that starts with parentheses is an expression. The role
			// graph can still capture nested column references for privacy,
			// but the bounded validity model cannot treat expression
			// functions as catalog columns.
			w.markMetadataIncomplete()
			if !w.parseParenExpr() {
				return false
			}
		} else {
			if !w.parseColumnName() {
				return false
			}
			if w.atPunct("(") && !indexParenIsPrefixLength(w.toks, w.pos) {
				w.markMetadataIncomplete()
			}
		}
		// Prefix length: col(10) / PG expressions are already handled by parentheses inside parseColumnName.
		if w.atPunct("(") {
			if !w.parseParenExpr() {
				return false
			}
		}
		w.skipIf("asc", "desc")
		if w.atWord("nulls") {
			w.pos++
			if !w.skipIf("first", "last") {
				return false
			}
		}
		if w.atPunct(",") {
			w.pos++
			continue
		}
		break
	}
	return true
}

func (w *walker) parseIndexModifiers() bool {
	for !w.eof() {
		switch {
		case w.atWord("using"): // MySQL USING BTREE (PG method name after ON is tolerated here)
			w.pos++
			if w.isIdentLike() || w.cur() != nil && w.cur().Kind == TokWord {
				if isControlledIndexMethod(w.cur().Text) {
					w.keepRawAt(w.pos)
				} else {
					w.markMetadataIncomplete()
				}
				w.pos++
			}
		case w.atWord("comment"):
			w.pos++
			if w.cur() != nil && w.cur().Kind == TokString {
				w.pos++
			} else {
				return false
			}
		case w.atWord("visible", "invisible"):
			// Keep anonymized (matching parseColumnAttrs) so a table combining
			// an INVISIBLE/VISIBLE column and index never trips forbiddenSet.
			w.pos++
		case w.atWord("key_block_size"):
			w.tryConsumeControlledTableOption()
		default:
			return true
		}
	}
	return true
}

var columnAttrExprStops = []string{
	",", ")",
	"not", "null", "comment",
	"auto_increment", "autoincrement", "identity",
	"primary", "unique", "check", "references",
	"on", "generated", "collate", "charset", "character",
	"after", "first", "invisible", "visible", "stored", "virtual", "using",
}

// parseColumnAttrs consumes column attributes until an element boundary (comma / right paren / constraint keyword).
func (w *walker) parseColumnAttrs() bool {
	for !w.eof() {
		ok, stop := w.parseColumnAttr()
		if stop {
			return ok
		}
		if !ok {
			return false
		}
	}
	return true
}

func (w *walker) parseColumnAttr() (bool, bool) {
	switch {
	case w.atPunct(",") || w.atPunct(")"):
		return true, true
	case w.atWord("null", "not"):
		w.pos++
	case w.atWord("default"):
		w.pos++
		if w.atWord("null") {
			w.pos++
			return true, false
		}
		w.parseExprSeq(false, false, columnAttrExprStops...)
	case w.atWord("auto_increment", "autoincrement", "identity", "primary", "unique",
		"unsigned", "signed", "zerofill", "invisible", "visible", "stored", "virtual",
		"instant", "comment_cant_appear"):
		if !w.parseColumnKeyModifier() {
			return false, false
		}
	case w.atWord("comment"):
		return w.parseColumnComment(), false
	case w.atWord("collate", "charset") || w.atWord("character"):
		return w.parseColumnCharset(), false
	case w.atWord("generated"):
		return w.parseColumnGenerated(), false
	case w.atWord("as"): // PG generated column shorthand
		w.pos++
		if !w.parseParenExpr() {
			return false, false
		}
		w.skipIf("stored", "virtual")
	case w.atWord("check"):
		w.pos++
		return w.parseParenExpr(), false
	case w.atWord("references"):
		return w.parseReferencesClause(), false
	case w.atWord("on"): // ON UPDATE CURRENT_TIMESTAMP
		w.pos++
		if !w.atWord("update") {
			return false, false
		}
		w.pos++
		w.parseExprSeq(false, false, columnAttrExprStops...)
	case w.atWord("first", "after"):
		w.pos++
		if w.isIdentLike() {
			w.markRole(privacy.KindColumn, mustName(*w.cur()))
			w.pos++
		}
	case w.atWord("using"):
		return w.parseColumnUsing(), false
	default:
		// Unknown DDL vocabulary may itself contain schema or vendor
		// metadata. Consume it structurally, anonymize it, and mark the
		// model-visible context incomplete.
		return w.consumeUnknownColumnAttr(), false
	}
	return true, false
}

func (w *walker) parseColumnKeyModifier() bool {
	if w.atWord("primary") {
		w.pos++
		if !w.atWord("key") {
			return false
		}
		w.pos++
		return true
	}
	w.pos++
	return true
}

func (w *walker) parseColumnComment() bool {
	w.pos++
	if w.cur() != nil && w.cur().Kind == TokString {
		w.pos++
		return true
	}
	return false
}

func (w *walker) parseColumnCharset() bool {
	isCollation := w.atWord("collate")
	w.pos++
	if w.atWord("set") {
		w.pos++
	}
	if w.isIdentLike() {
		controlled := isControlledCharset(w.cur().Text)
		if isCollation {
			controlled = isControlledCollation(w.cur().Text)
		}
		if controlled {
			w.keepRawAt(w.pos)
		} else {
			w.markMetadataIncomplete()
		}
		w.pos++
		return true
	}
	if w.cur() != nil && w.cur().Kind == TokString {
		w.markMetadataIncomplete()
		w.pos++
		return true
	}
	return false
}

func (w *walker) parseColumnGenerated() bool {
	w.pos++
	if w.atWord("always") {
		w.pos++
	} else if w.atWord("by") {
		w.pos++
		if !w.atWord("default") {
			return false
		}
		w.pos++
	} else {
		return false
	}
	if !w.atWord("as") {
		return false
	}
	w.pos++
	if w.atWord("identity") {
		// Keep anonymized (matching parseColumnAttrs and DROP IDENTITY) so
		// a statement combining a column named identity or DROP IDENTITY
		// never trips forbiddenSet.
		w.pos++
		if w.atPunct("(") {
			return w.parseParenExpr()
		}
		return true
	}
	if !w.parseParenExpr() {
		return false
	}
	w.skipIf("stored", "virtual")
	return true
}

func (w *walker) parseColumnUsing() bool {
	w.pos++
	if !w.isIdentLike() {
		return false
	}
	if isControlledIndexMethod(w.cur().Text) {
		w.keepRawAt(w.pos)
	} else {
		w.markMetadataIncomplete()
	}
	w.pos++
	return true
}

func (w *walker) consumeUnknownColumnAttr() bool {
	t := w.cur()
	if t != nil && (t.Kind == TokWord || t.Kind == TokString || t.Kind == TokNumber) {
		w.markMetadataIncomplete()
		w.pos++
		return true
	}
	return false
}

// parseAlterActions parses the list of ALTER actions.
func (w *walker) parseAlterActions() {
	for {
		if w.eof() {
			return
		}
		ok, wasTableOption := w.parseAlterAction()
		if !ok {
			return
		}
		if w.atPunct(",") {
			w.pos++
			continue
		}
		if wasTableOption && w.isAlterTableOptionStart() {
			continue
		}
		return
	}
}

func (w *walker) parseAlterAction() (bool, bool) {
	switch {
	case w.atWord("add"):
		return w.parseAlterAdd(), false
	case w.atWord("drop"):
		return w.parseAlterDrop(), false
	case w.atWord("modify", "change"):
		return w.parseAlterModify(w.atWord("change")), false
	case w.atWord("rename"):
		return w.parseAlterRename(), false
	case w.atWord("alter"):
		return w.parseAlterAlter(), false
	case w.atWord("convert"):
		return w.parseAlterConvert(), false
	case w.atWord("comment"):
		return w.parseAlterCommentOption(), true
	case w.atWord("engine"):
		return w.parseAlterEngineOption(), true
	case w.atWord("default", "charset", "character", "collate"):
		return w.parseAlterCharsetOption(), true
	case w.tryConsumeControlledTableOption():
		// Handled single MySQL ALTER TABLE option (ALGORITHM/LOCK/AUTO_INCREMENT/ROW_FORMAT/etc.).
		return true, true
	case w.atWord("enable", "disable", "validate", "owner", "cluster", "set", "attach", "detach", "replica"):
		return w.parseAlterRawOptions(), false
	default:
		w.fail()
		return false, false
	}
}

func (w *walker) parseAlterAdd() bool {
	w.pos++
	switch {
	case w.atWord("column"):
		w.pos++
		w.skipIfNotExists()
		return w.parseAlterColumnDefinition()
	case w.atWord("primary"):
		w.pos++
		if !w.atWord("key") {
			w.fail()
			return false
		}
		w.pos++
		if !w.parseIndexTail("") {
			w.fail()
			return false
		}
	case w.atWord("unique", "fulltext", "spatial"):
		w.pos++
		w.skipIf("key", "index")
		w.skipIfNotExists()
		name := w.parseAlterIndexName(privacy.KindIndex)
		if !w.parseIndexTail(name) {
			w.fail()
			return false
		}
	case w.atWord("index", "key"):
		w.pos++
		w.skipIfNotExists()
		name := w.parseAlterIndexName(privacy.KindIndex)
		if !w.parseIndexTail(name) {
			w.fail()
			return false
		}
	case w.atWord("constraint"):
		return w.parseAlterAddConstraint()
	case w.atWord("foreign"):
		return w.parseAlterAddForeign()
	case w.atWord("check"):
		w.pos++
		if !w.parseParenExpr() {
			w.fail()
			return false
		}
	default:
		// ADD [COLUMN] may omit COLUMN.
		w.skipIfNotExists()
		return w.parseAlterColumnDefinition()
	}
	return true
}

func (w *walker) parseAlterIndexName(kind privacy.IdentifierKind) string {
	name := ""
	if w.isIdentLike() && !w.atPunct("(") {
		name = mustName(*w.cur())
		w.markRoleWithRelation(kind, name, RelationDefine)
		w.pos++
	}
	return name
}

func (w *walker) parseAlterAddConstraint() bool {
	w.pos++
	name := ""
	if w.isIdentLike() {
		name = mustName(*w.cur())
		w.markRoleWithRelation(privacy.KindConstraint, name, RelationDefine)
		w.pos++
	}
	switch {
	case w.atWord("foreign"):
		w.pos++
		if !w.atWord("key") {
			w.fail()
			return false
		}
		w.pos++
		if !w.parseIndexTail(name) || !w.parseReferencesClause() {
			w.fail()
			return false
		}
	case w.atWord("unique"):
		w.pos++
		w.skipIf("key", "index")
		if !w.parseIndexTail(name) {
			w.fail()
			return false
		}
	case w.atWord("check"):
		w.pos++
		if !w.parseParenExpr() {
			w.fail()
			return false
		}
	default:
		w.fail()
		return false
	}
	return true
}

func (w *walker) parseAlterAddForeign() bool {
	w.pos++
	if !w.atWord("key") {
		w.fail()
		return false
	}
	w.pos++
	if !w.parseIndexTail("") || !w.parseReferencesClause() {
		w.fail()
		return false
	}
	return true
}

func (w *walker) parseAlterDrop() bool {
	w.pos++
	w.skipIf("column")
	switch {
	case w.atWord("primary"):
		w.pos++
		if !w.atWord("key") {
			w.fail()
			return false
		}
		w.pos++
	case w.atWord("index", "key"):
		w.pos++
		w.skipIfExists()
		if !w.dropName(privacy.KindIndex) {
			return false
		}
	case w.atWord("foreign"):
		w.pos++
		if !w.atWord("key") {
			w.fail()
			return false
		}
		w.pos++
		w.skipIfExists()
		if !w.dropName(privacy.KindConstraint) {
			return false
		}
	case w.atWord("constraint", "check"):
		w.pos++
		w.skipIfExists()
		if !w.dropName(privacy.KindConstraint) {
			return false
		}
	default:
		w.skipIfExists()
		if !w.dropName(privacy.KindColumn) {
			return false
		}
	}
	w.skipIf("cascade", "restrict")
	return true
}

func (w *walker) parseAlterModify(isChange bool) bool {
	w.pos++
	w.skipIf("column")
	if !w.isIdentLike() {
		w.fail()
		return false
	}
	w.markRole(privacy.KindColumn, mustName(*w.cur()))
	w.res.roles[w.pos].relation = RelationTarget
	w.pos++
	if isChange {
		if !w.isIdentLike() {
			w.fail()
			return false
		}
		w.markRole(privacy.KindColumn, mustName(*w.cur()))
		w.res.roles[w.pos].relation = RelationDefine
		w.pos++
	}
	return w.parseAlterColumnDefinition()
}

func (w *walker) parseAlterColumnDefinition() bool {
	old := w.columnRelation
	w.columnRelation = RelationDefine
	ok := w.parseColumnDefinition()
	w.columnRelation = old
	if !ok {
		w.fail()
	}
	return ok
}

func (w *walker) parseAlterRename() bool {
	w.pos++
	switch {
	case w.atWord("column"):
		w.pos++
		return w.parseAlterRenamePair(privacy.KindColumn, RelationTarget, RelationDefine, true)
	case w.atWord("index", "key"):
		w.pos++
		return w.parseAlterRenamePair(privacy.KindIndex, "", "", false)
	case w.atWord("to", "as"):
		w.pos++
		if !w.parseTableRef(false) {
			w.fail()
			return false
		}
	default:
		if !w.parseTableRef(false) {
			w.fail()
			return false
		}
	}
	return true
}

func (w *walker) parseAlterRenamePair(kind privacy.IdentifierKind, targetRelation, defineRelation Relation, setRelation bool) bool {
	if !w.isIdentLike() {
		w.fail()
		return false
	}
	w.markRole(kind, mustName(*w.cur()))
	if setRelation {
		w.res.roles[w.pos].relation = targetRelation
	}
	w.pos++
	if !w.atWord("to") {
		w.fail()
		return false
	}
	w.pos++
	if !w.isIdentLike() {
		w.fail()
		return false
	}
	w.markRole(kind, mustName(*w.cur()))
	if setRelation {
		w.res.roles[w.pos].relation = defineRelation
	}
	w.pos++
	return true
}

func (w *walker) parseAlterAlter() bool {
	w.pos++
	w.skipIf("column")
	if !w.isIdentLike() {
		w.fail()
		return false
	}
	w.markRole(privacy.KindColumn, mustName(*w.cur()))
	w.pos++
	return w.parseAlterColumnOperation()
}

func (w *walker) parseAlterColumnOperation() bool {
	switch {
	case w.atWord("set"):
		return w.parseAlterColumnSet()
	case w.atWord("drop"):
		w.pos++
		if !w.skipIf("default", "not", "expression", "identity") {
			w.fail()
			return false
		}
		if w.atWord("null") {
			w.pos++
		}
	case w.atWord("type"):
		w.pos++
		if !w.parseTypeName() {
			w.fail()
			return false
		}
	case w.atWord("add", "drop"):
		w.pos++
		if !w.skipIf("generated") {
			w.fail()
			return false
		}
	default:
		w.fail()
		return false
	}
	return true
}

func (w *walker) parseAlterColumnSet() bool {
	w.pos++
	if w.atWord("default") {
		w.pos++
		w.parseExprSeq(false, false, ",", ")", "cascade")
		return true
	}
	if w.atWord("not") {
		w.pos++
		if !w.atWord("null") {
			w.fail()
			return false
		}
		w.pos++
		return true
	}
	w.fail()
	return false
}

func (w *walker) parseAlterConvert() bool {
	w.pos++
	if !w.atWord("to") {
		w.fail()
		return false
	}
	w.pos++
	w.consumeRawOptions()
	return true
}

func (w *walker) parseAlterCommentOption() bool {
	w.pos++
	if w.atPunct("=") {
		w.pos++
	}
	if w.cur() != nil && w.cur().Kind == TokString {
		w.pos++
		return true
	}
	w.fail()
	return false
}

func (w *walker) parseAlterEngineOption() bool {
	w.pos++
	if w.atPunct("=") {
		w.pos++
	}
	if w.cur() != nil && w.cur().Kind == TokWord {
		if isControlledStorageEngine(w.cur().Text) {
			w.keepRawAt(w.pos)
		} else {
			w.markMetadataIncomplete()
		}
		w.pos++
		return true
	}
	w.fail()
	return false
}

func (w *walker) parseAlterCharsetOption() bool {
	w.skipIf("default")
	if w.atWord("character") {
		w.pos++
		if !w.atWord("set") {
			w.fail()
			return false
		}
		w.pos++
		return w.parseAlterCharsetValue()
	}
	if w.atWord("charset", "collate") {
		isCollation := w.atWord("collate")
		w.pos++
		if w.atPunct("=") {
			w.pos++
		}
		if w.cur() == nil || w.cur().Kind != TokWord {
			w.fail()
			return false
		}
		w.recordAlterCharsetValue(isCollation)
		w.pos++
		return true
	}
	w.fail()
	return false
}

func (w *walker) parseAlterCharsetValue() bool {
	if w.atPunct("=") {
		w.pos++
	}
	if w.cur() == nil || w.cur().Kind != TokWord {
		w.fail()
		return false
	}
	w.recordAlterCharsetValue(false)
	w.pos++
	return true
}

func (w *walker) recordAlterCharsetValue(isCollation bool) {
	controlled := isControlledCharset(w.cur().Text)
	if isCollation {
		controlled = isControlledCollation(w.cur().Text)
	}
	if controlled {
		w.keepRawAt(w.pos)
	} else {
		w.markMetadataIncomplete()
	}
}

func (w *walker) parseAlterRawOptions() bool {
	w.pos++
	w.consumeRawOptions()
	return true
}
