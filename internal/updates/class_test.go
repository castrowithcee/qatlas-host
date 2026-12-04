package updates

import "testing"

func TestClassOfNamesTheClassOfEachFixedText(t *testing.T) {
	for text, want := range map[string]string{
		textRateLimited: classRateLimited, textUnreachable: classUnreachable, textTimeout: classTimeout,
		textServerError: classServerError, textInvalidAnswer: classInvalidAnswer, textAuth: classUnauthorized,
		textNotFound: classNotFound, textNoCredential: classNoCredential,
		textBadImage: "", "a text an older version stored": "",
	} {
		if got := ClassOf(text); got != want {
			t.Errorf("ClassOf(%q) = %q, want %q", text, got, want)
		}
	}
}
