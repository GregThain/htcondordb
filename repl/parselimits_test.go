package repl

import (
	"strings"
	"testing"

	"github.com/PelicanPlatform/classad/classad"
)

func wantParseError(t *testing.T, name, sql, want string) {
	t.Helper()
	if _, err := Parse(sql); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: got %v, want an error containing %q", name, err, want)
	}
}

// Every way a statement can nest is refused past the bound rather than recursed into.
func TestParseNestingIsBounded(t *testing.T) {
	const over = maxNesting + 1
	rep := strings.Repeat
	wantParseError(t, "CASE conditions", "SELECT "+rep("CASE WHEN ", over)+"1"+rep(" THEN 1 END", over)+" FROM t", "deep")
	wantParseError(t, "scalar subqueries", "SELECT a FROM t WHERE a = "+rep("(SELECT a FROM t WHERE a = ", over)+"1"+rep(")", over), "deep")
	wantParseError(t, "derived tables", "SELECT a FROM "+rep("(SELECT a FROM ", over)+"t"+rep(") x", over), "deep")
	wantParseError(t, "EXPLAIN", rep("EXPLAIN ", over)+"SELECT a FROM t", "EXPLAIN cannot wrap another EXPLAIN")

	ok := "SELECT " + rep("CASE WHEN ", 20) + "true" + rep(" THEN true ELSE false END", 20) + " FROM t"
	if _, err := Parse(ok); err != nil {
		t.Errorf("20 nested CASEs: %v", err)
	}
	// Siblings do not add up.
	wide := "SELECT " + strings.TrimSuffix(rep("CASE WHEN a THEN 1 END, ", 4*maxNesting), ", ") + " FROM t"
	if _, err := Parse(wide); err != nil {
		t.Errorf("many sibling CASEs: %v", err)
	}
}

// A CASE operand is repeated for each WHEN, so CASEs nested there are bounded by the size of their
// translation, well inside the nesting bound.
func TestCaseExpansionIsBounded(t *testing.T) {
	const n = maxNesting / 2
	wantParseError(t, "nested operands", "SELECT "+strings.Repeat("CASE ", n)+"a"+
		strings.Repeat(" WHEN 1 THEN 1 WHEN 2 THEN 2 END", n)+" FROM t", "expand to more than")
}

// A subquery that does not parse is an error, not a nil statement to be filled in.
func TestSubqueryParseErrorIsReported(t *testing.T) {
	for _, sql := range []string{
		"SELECT a FROM t WHERE a = (SELECT )",
		"SELECT a FROM t WHERE a IN (SELECT a FROM )",
		"SELECT a FROM (SELECT ) x",
	} {
		if _, err := Parse(sql); err == nil {
			t.Errorf("%s: parsed", sql)
		}
	}
}

// CASE keeps its translation, arm for arm.
func TestCaseTranslation(t *testing.T) {
	for sql, want := range map[string]string{
		"CASE WHEN a THEN 1 WHEN b THEN 2 ELSE 3 END": "((a) ? (1) : ((b) ? (2) : (3)))",
		"CASE a WHEN 1 THEN 10 WHEN 2 THEN 20 END":    "(((a) == (1)) ? (10) : (((a) == (2)) ? (20) : (undefined)))",
	} {
		st, err := Parse("SELECT " + sql + " AS x FROM t")
		if err != nil {
			t.Fatal(err)
		}
		if got := st.Items[0].Expr; got != want {
			t.Errorf("%s\n got %s\nwant %s", sql, got, want)
		}
		if _, err := classad.ParseExpr(st.Items[0].Expr); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
