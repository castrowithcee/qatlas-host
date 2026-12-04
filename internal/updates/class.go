package updates

// ClassOf names the failure class of a stored fixed error text, as causeOf names it for the log. The stored
// result holds no class, so the text decides; a text of no class, such as one an older version stored, gives "".
func ClassOf(text string) string {
	switch text {
	case textRateLimited:
		return classRateLimited
	case textUnreachable:
		return classUnreachable
	case textTimeout:
		return classTimeout
	case textServerError:
		return classServerError
	case textInvalidAnswer:
		return classInvalidAnswer
	case textAuth:
		return classUnauthorized
	case textNotFound:
		return classNotFound
	case textNoCredential:
		return classNoCredential
	}
	return ""
}
