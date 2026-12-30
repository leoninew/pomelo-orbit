package db

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	migrationfiles "github.com/leoninew/pomelo-orbit/sql"
)

type foreignKeySpec struct {
	Table     string
	Column    string
	RefTable  string
	RefColumn string
	OnDelete  string
}

func (f foreignKeySpec) key() string {
	return fmt.Sprintf("%s.%s->%s.%s", f.Table, f.Column, f.RefTable, f.RefColumn)
}

type parsedFK struct {
	Name string
	Spec foreignKeySpec
}

var (
	reSQLLineComment = regexp.MustCompile(`--[^\n]*`)
	reSQLBlockComm   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reCreateTable    = regexp.MustCompile(`(?is)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\((.*)\)\s*(?:ENGINE\s*=.*)?$`)
	reDropTable      = regexp.MustCompile(`(?is)^DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?([` + "`" + `"]?\w+[` + "`" + `"]?)`)
	reRenameTable    = regexp.MustCompile(`(?is)^RENAME\s+TABLE\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+TO\s+([` + "`" + `"]?\w+[` + "`" + `"]?)`)
	reAlterTable     = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+(.+)$`)
	reAlterRename    = regexp.MustCompile(`(?is)^RENAME\s+(?:TO\s+)?([` + "`" + `"]?\w+[` + "`" + `"]?)$`)
	reAlterDropFK    = regexp.MustCompile(`(?is)DROP\s+FOREIGN\s+KEY\s+([` + "`" + `"]?\w+[` + "`" + `"]?)`)
	reAlterAddFK     = regexp.MustCompile(`(?is)ADD\s+(?:CONSTRAINT\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+)?FOREIGN\s+KEY\s*\(\s*([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\)\s*REFERENCES\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\(\s*([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\)(?:\s+ON\s+DELETE\s+(CASCADE|SET\s+NULL|RESTRICT|NO\s+ACTION))?`)
	reTableFK        = regexp.MustCompile(`(?is)(?:CONSTRAINT\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+)?FOREIGN\s+KEY\s*\(\s*([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\)\s*REFERENCES\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\(\s*([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\)(?:\s+ON\s+DELETE\s+(CASCADE|SET\s+NULL|RESTRICT|NO\s+ACTION))?`)
	reInlineFK       = regexp.MustCompile(`(?is)^([` + "`" + `"]?\w+[` + "`" + `"]?)\s+.*?\bREFERENCES\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\(\s*([` + "`" + `"]?\w+[` + "`" + `"]?)\s*\)(?:\s+ON\s+DELETE\s+(CASCADE|SET\s+NULL|RESTRICT|NO\s+ACTION))?`)
	reCreateIndex    = regexp.MustCompile(`(?is)^CREATE\s+(?:UNIQUE\s+)?INDEX\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+ON\s+([` + "`" + `"]?\w+[` + "`" + `"]?)`)
	reDropIndex      = regexp.MustCompile(`(?is)^DROP\s+INDEX\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\s+ON\s+([` + "`" + `"]?\w+[` + "`" + `"]?)`)
)

func TestMySQLForeignKeyParityWithSQLiteAndSchema(t *testing.T) {
	t.Parallel()
	sqliteFKs := collectSQLiteForeignKeys(t)
	if len(sqliteFKs) != 60 {
		t.Fatalf("expected 60 SQLite foreign keys, got %d", len(sqliteFKs))
	}
	for fkKey, wantAction := range map[string]string{
		"user_role.user_id->user.id":                                    "CASCADE",
		"project_member.user_id->user.id":                               "CASCADE",
		"service.project_id->project.id":                                "NO ACTION",
		"environment.project_id->project.id":                            "NO ACTION",
		"environment.gateway_application_id->application.id":            "NO ACTION",
		"pipeline_stage_run.pipeline_run_id->pipeline_run.id":           "CASCADE",
		"pipeline_run_version_binding.pipeline_run_id->pipeline_run.id": "CASCADE",
		"pipeline.project_id->project.id":                               "NO ACTION",
		"pipeline_stage_node.pipeline_id->pipeline.id":                  "CASCADE",
		"pipeline_stage_registry.stage_id->pipeline_stage_node.id":      "CASCADE",
	} {
		if got, ok := sqliteFKs[fkKey]; !ok || got != wantAction {
			t.Fatalf("SQLite FK %s = (%q, exists=%v), want %q", fkKey, got, ok, wantAction)
		}
	}
	for _, removedKey := range []string{
		"repository.project_id->project.id",
		"repository_credential.project_id->project.id",
		"pipeline_run_output.source_output_id->pipeline_run_output.id",
		"pipeline_stage.pipeline_id->pipeline.id",
		"pipeline_stage_reference.pipeline_id->pipeline.id",
		"pipeline_stage_registry.stage_id->pipeline_stage.id",
	} {
		if _, ok := sqliteFKs[removedKey]; ok {
			t.Fatalf("SQLite FK %s should have been removed", removedKey)
		}
	}

	entries, err := fs.ReadDir(migrationfiles.Files, "migration/mysql")
	if err != nil {
		t.Fatal(err)
	}
	var upFiles []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".up.sql") {
			upFiles = append(upFiles, entry.Name())
		}
	}
	sort.Strings(upFiles)

	mysqlState := make(map[string][]parsedFK)
	for _, name := range upFiles {
		data, err := fs.ReadFile(migrationfiles.Files, "migration/mysql/"+name)
		if err != nil {
			t.Fatal(err)
		}
		applyMySQLMigrationSQL(mysqlState, string(data))
	}

	mysqlFKs := flattenFKState(mysqlState)
	assertFKSetEqual(t, "SQLite vs MySQL migrations", sqliteFKs, mysqlFKs)

	schemaData, err := os.ReadFile(filepath.Join("..", "..", "..", "sql", "schema", "mysql.sql"))
	if err != nil {
		t.Fatal(err)
	}
	schemaState := make(map[string][]parsedFK)
	applyMySQLMigrationSQL(schemaState, string(schemaData))
	schemaFKs := flattenFKState(schemaState)
	assertFKSetEqual(t, "MySQL migrations vs sql/schema/mysql.sql", mysqlFKs, schemaFKs)

	if got := schemaFKs["user_role.role_id->role.id"]; got != "NO ACTION" {
		t.Fatalf("sql/schema/mysql.sql user_role.role_id ON DELETE = %q, want NO ACTION", got)
	}

	up74, err := fs.ReadFile(migrationfiles.Files, "migration/mysql/000074_mysql_foreign_key_parity.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down74, err := fs.ReadFile(migrationfiles.Files, "migration/mysql/000074_mysql_foreign_key_parity.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	assertMigration000074UpCleanupOrder(t, string(up74))
	assertMigration000074DownSymmetry(t, string(up74), string(down74))
}

func assertMigration000074UpCleanupOrder(t *testing.T, upRaw string) {
	t.Helper()
	cleanUp := reSQLLineComment.ReplaceAllString(reSQLBlockComm.ReplaceAllString(upRaw, " "), "")
	reDeleteFrom := regexp.MustCompile(`(?is)^DELETE\s+\w+\s+FROM\s+([` + "`" + `"]?\w+[` + "`" + `"]?)\b`)
	deleteOrder := make(map[string]int)
	pipelineStageGuarded := false
	for idx, stmt := range strings.Split(cleanUp, ";") {
		stmt = strings.TrimSpace(stmt)
		m := reDeleteFrom.FindStringSubmatch(stmt)
		if m == nil {
			continue
		}
		table := cleanIdent(m[1])
		deleteOrder[table] = idx
		if table == "pipeline_stage" && strings.Contains(strings.ToUpper(stmt), "PIPELINE_ID IS NOT NULL") {
			pipelineStageGuarded = true
		}
	}
	requireBefore := func(parent, child string) {
		t.Helper()
		pIdx, pOK := deleteOrder[parent]
		cIdx, cOK := deleteOrder[child]
		if !pOK || !cOK {
			t.Fatalf("000074.up.sql missing DELETE cleanup for %s (ok=%v) or %s (ok=%v)", parent, pOK, child, cOK)
		}
		if pIdx >= cIdx {
			t.Fatalf("000074.up.sql must delete orphan %s (stmt %d) before %s (stmt %d)", parent, pIdx, child, cIdx)
		}
	}
	for _, child := range []string{"service_component_endpoint", "service_component_env", "service_component_mount", "service_component_resource"} {
		requireBefore("service_component", child)
	}
	requireBefore("deployment_dialogue_conversation", "deployment_dialogue_message")
	requireBefore("version", "version_component")
	for _, child := range []string{
		"version_component_dependency", "version_component_device", "version_component_endpoint",
		"version_component_env", "version_component_healthcheck", "version_component_mount",
		"version_component_resource", "version_component_tmpfs", "version_component_ulimit",
	} {
		requireBefore("version_component", child)
	}
	if !pipelineStageGuarded {
		t.Fatalf("000074.up.sql DELETE pipeline_stage must guard pipeline_id IS NOT NULL")
	}
}

func collectSQLiteForeignKeys(t *testing.T) map[string]string {
	t.Helper()
	database := openLatestMigratedSQLiteDB(t)
	rows, err := database.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> 'schema_migrations' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	_ = rows.Close()

	result := make(map[string]string)
	for _, table := range tables {
		fkRows, err := database.Query(`PRAGMA foreign_key_list("` + table + `")`)
		if err != nil {
			t.Fatal(err)
		}
		for fkRows.Next() {
			var id, seq int
			var refTable, fromCol, toCol, onUpdate, onDelete, match string
			if err := fkRows.Scan(&id, &seq, &refTable, &fromCol, &toCol, &onUpdate, &onDelete, &match); err != nil {
				_ = fkRows.Close()
				t.Fatal(err)
			}
			spec := foreignKeySpec{
				Table:     strings.ToLower(table),
				Column:    strings.ToLower(fromCol),
				RefTable:  strings.ToLower(refTable),
				RefColumn: strings.ToLower(toCol),
				OnDelete:  normalizeFKAction(onDelete),
			}
			result[spec.key()] = spec.OnDelete
		}
		if err := fkRows.Err(); err != nil {
			_ = fkRows.Close()
			t.Fatal(err)
		}
		_ = fkRows.Close()
	}
	return result
}

func applyMySQLMigrationSQL(state map[string][]parsedFK, raw string) {
	cleaned := reSQLBlockComm.ReplaceAllString(raw, " ")
	cleaned = reSQLLineComment.ReplaceAllString(cleaned, "")
	for _, stmt := range strings.Split(cleaned, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if m := reCreateTable.FindStringSubmatch(stmt); m != nil {
			table := cleanIdent(m[1])
			fks := parseTableForeignKeys(table, m[2])
			state[table] = fks
			continue
		}
		if m := reDropTable.FindStringSubmatch(stmt); m != nil {
			delete(state, cleanIdent(m[1]))
			continue
		}
		if m := reRenameTable.FindStringSubmatch(stmt); m != nil {
			oldName, newName := cleanIdent(m[1]), cleanIdent(m[2])
			moveTableFKs(state, oldName, newName)
			continue
		}
		if m := reAlterTable.FindStringSubmatch(stmt); m != nil {
			table := cleanIdent(m[1])
			for _, clause := range splitTopLevel(m[2]) {
				clause = strings.TrimSpace(clause)
				if rm := reAlterRename.FindStringSubmatch(clause); rm != nil {
					newName := cleanIdent(rm[1])
					moveTableFKs(state, table, newName)
					table = newName
					continue
				}
				if dm := reAlterDropFK.FindStringSubmatch(clause); dm != nil {
					name := cleanIdent(dm[1])
					filtered := state[table][:0]
					for _, fk := range state[table] {
						if fk.Name != name {
							filtered = append(filtered, fk)
						}
					}
					state[table] = filtered
					continue
				}
				if am := reAlterAddFK.FindStringSubmatch(clause); am != nil {
					state[table] = append(state[table], parsedFK{
						Name: cleanIdent(am[1]),
						Spec: foreignKeySpec{
							Table:     table,
							Column:    cleanIdent(am[2]),
							RefTable:  cleanIdent(am[3]),
							RefColumn: cleanIdent(am[4]),
							OnDelete:  normalizeFKAction(am[5]),
						},
					})
				}
			}
		}
	}
}

func moveTableFKs(state map[string][]parsedFK, oldName, newName string) {
	items := state[oldName]
	delete(state, oldName)
	for i := range items {
		items[i].Spec.Table = newName
	}
	state[newName] = items
}

func parseTableForeignKeys(table, body string) []parsedFK {
	var result []parsedFK
	for _, part := range splitTopLevel(body) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		upper := strings.ToUpper(part)
		if strings.HasPrefix(upper, "FOREIGN KEY") || (strings.HasPrefix(upper, "CONSTRAINT") && strings.Contains(upper, "FOREIGN KEY")) {
			if m := reTableFK.FindStringSubmatch(part); m != nil {
				result = append(result, parsedFK{
					Name: cleanIdent(m[1]),
					Spec: foreignKeySpec{
						Table:     table,
						Column:    cleanIdent(m[2]),
						RefTable:  cleanIdent(m[3]),
						RefColumn: cleanIdent(m[4]),
						OnDelete:  normalizeFKAction(m[5]),
					},
				})
			}
			continue
		}
		if strings.HasPrefix(upper, "PRIMARY KEY") || strings.HasPrefix(upper, "UNIQUE") || strings.HasPrefix(upper, "KEY ") || strings.HasPrefix(upper, "INDEX ") || strings.HasPrefix(upper, "CHECK") || strings.HasPrefix(upper, "CONSTRAINT") {
			continue
		}
		if m := reInlineFK.FindStringSubmatch(part); m != nil {
			result = append(result, parsedFK{
				Spec: foreignKeySpec{
					Table:     table,
					Column:    cleanIdent(m[1]),
					RefTable:  cleanIdent(m[2]),
					RefColumn: cleanIdent(m[3]),
					OnDelete:  normalizeFKAction(m[4]),
				},
			})
		}
	}
	return result
}

func flattenFKState(state map[string][]parsedFK) map[string]string {
	out := make(map[string]string)
	for _, items := range state {
		for _, fk := range items {
			out[fk.Spec.key()] = fk.Spec.OnDelete
		}
	}
	return out
}

func assertFKSetEqual(t *testing.T, label string, want, got map[string]string) {
	t.Helper()
	var diffs []string
	for k, w := range want {
		g, ok := got[k]
		if !ok {
			diffs = append(diffs, fmt.Sprintf("missing %s (want ON DELETE %s)", k, w))
			continue
		}
		if g != w {
			diffs = append(diffs, fmt.Sprintf("mismatch %s: want %s, got %s", k, w, g))
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok {
			diffs = append(diffs, fmt.Sprintf("extra %s (ON DELETE %s)", k, g))
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Fatalf("%s foreign key drift (%d):\n%s", label, len(diffs), strings.Join(diffs, "\n"))
	}
}

func assertMigration000074DownSymmetry(t *testing.T, upRaw, downRaw string) {
	t.Helper()
	cleanUp := reSQLLineComment.ReplaceAllString(reSQLBlockComm.ReplaceAllString(upRaw, " "), "")
	cleanDown := reSQLLineComment.ReplaceAllString(reSQLBlockComm.ReplaceAllString(downRaw, " "), "")

	upFKs := make(map[string]string)
	upIndexes := make(map[string]string)
	for _, stmt := range strings.Split(cleanUp, ";") {
		stmt = strings.TrimSpace(stmt)
		if m := reCreateIndex.FindStringSubmatch(stmt); m != nil {
			upIndexes[cleanIdent(m[1])] = cleanIdent(m[2])
			continue
		}
		if m := reAlterTable.FindStringSubmatch(stmt); m != nil {
			table := cleanIdent(m[1])
			if am := reAlterAddFK.FindStringSubmatch(m[2]); am != nil {
				upFKs[cleanIdent(am[1])] = table
			}
		}
	}
	if len(upFKs) != 39 {
		t.Fatalf("000074.up.sql FK count = %d, want 39", len(upFKs))
	}
	if len(upIndexes) != 5 {
		t.Fatalf("000074.up.sql index count = %d, want 5", len(upIndexes))
	}

	downFKs := make(map[string]string)
	downIndexes := make(map[string]string)
	lastDropFKPos := -1
	firstDropIdxPos := -1
	for idx, stmt := range strings.Split(cleanDown, ";") {
		stmt = strings.TrimSpace(stmt)
		if m := reAlterTable.FindStringSubmatch(stmt); m != nil {
			if dm := reAlterDropFK.FindStringSubmatch(m[2]); dm != nil {
				downFKs[cleanIdent(dm[1])] = cleanIdent(m[1])
				lastDropFKPos = idx
			}
			continue
		}
		if m := reDropIndex.FindStringSubmatch(stmt); m != nil {
			downIndexes[cleanIdent(m[1])] = cleanIdent(m[2])
			if firstDropIdxPos == -1 {
				firstDropIdxPos = idx
			}
		}
	}
	if lastDropFKPos >= firstDropIdxPos || firstDropIdxPos == -1 {
		t.Fatalf("000074.down.sql must drop all foreign keys before dropping indexes (lastDropFK=%d, firstDropIdx=%d)", lastDropFKPos, firstDropIdxPos)
	}
	for name, table := range upFKs {
		if downFKs[name] != table {
			t.Fatalf("000074.down.sql missing DROP FOREIGN KEY %s ON %s", name, table)
		}
	}
	for name, table := range upIndexes {
		if downIndexes[name] != table {
			t.Fatalf("000074.down.sql missing DROP INDEX %s ON %s", name, table)
		}
	}
	if len(downFKs) != len(upFKs) || len(downIndexes) != len(upIndexes) {
		t.Fatalf("000074.down.sql mismatch: downFKs=%d upFKs=%d downIndexes=%d upIndexes=%d", len(downFKs), len(upFKs), len(downIndexes), len(upIndexes))
	}
}

func splitTopLevel(input string) []string {
	var parts []string
	depth := 0
	start := 0
	inSingle := false
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if inSingle {
			continue
		}
		switch ch {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, input[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, input[start:])
	return parts
}

func cleanIdent(raw string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(raw), "`\""))
}

func normalizeFKAction(raw string) string {
	normalized := strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(raw)), " "))
	if normalized == "" || normalized == "RESTRICT" {
		return "NO ACTION"
	}
	return normalized
}
