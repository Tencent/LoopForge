package domain

import (
	"strings"
	"testing"
)

func TestParseGateAnswerOptions(t *testing.T) {
	const prefix = `{"decision":"human","reason":"choose","actionRequired":"Which?"`
	got, err := ParseGateResult([]byte(prefix + `,"answerOptions":[" A ","B"]}`))
	if err != nil || strings.Join(got.AnswerOptions, ",") != "A,B" {
		t.Fatalf("unexpected choices: %+v, %v", got, err)
	}
	for _, data := range []string{
		prefix + `,"answerOptions":null}`,
		prefix + `,"answerOptions":["A"," A "]}`,
		prefix + `,"answerOptions":["A","B"],"route":"yes"}`,
		`{"decision":"pass","reason":"ok","answerOptions":["A","B"]}`,
	} {
		if _, err := ParseGateResult([]byte(data)); err == nil {
			t.Fatalf("accepted invalid choices: %s", data)
		}
	}
	if _, err := ParseGateResult([]byte(prefix + `}`)); err != nil {
		t.Fatal(err)
	}
}
