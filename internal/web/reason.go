package web

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/i18n"
)

// reasons are the failures that the server writes down, in English for its log and for the API,
// with the key of what the pages say of them. A message takes what the expression captures, and the
// first expression that matches counts.
var reasons = []struct {
	failure *regexp.Regexp
	key     string
}{
	{regexp.MustCompile(`^read feed: `), "reason.not_feed"},
	{regexp.MustCompile(`^look up the podcast: the podcast directory has no feed`), "reason.directory_no_feed"},
	{regexp.MustCompile(`^look up the podcast: `), "reason.directory"},
	{regexp.MustCompile(`HTTP status (404|410)\b`), "reason.gone"},
	{regexp.MustCompile(`HTTP status (401|403)\b`), "reason.refused"},
	{regexp.MustCompile(`HTTP status (429)\b`), "reason.wait"},
	{regexp.MustCompile(`HTTP status (5\d\d)\b`), "reason.trouble"},
	{regexp.MustCompile(`HTTP status (\d+)`), "reason.unexpected"},
	{regexp.MustCompile(`^received ([^;\s]+).* instead of audio$`), "reason.not_audio"},
	{regexp.MustCompile(`^received an empty file$`), "reason.empty"},
	{regexp.MustCompile(`^received \d+ bytes instead of \d+$`), "reason.incomplete"},
	{regexp.MustCompile(`^no data received for too long$`), "reason.stalled"},
	{regexp.MustCompile(`audio file larger than`), "reason.too_big"},
	{regexp.MustCompile(`feed larger than`), "reason.feed_too_big"},
	{regexp.MustCompile(`redirects to one without any known episode$`), "reason.feed_moved"},
	{regexp.MustCompile(`stopped after \d+ redirects$`), "reason.redirects"},
	{regexp.MustCompile(`address of a local network$`), "reason.local"},
	{regexp.MustCompile(`(?:not a valid|not a valid audio|not an absolute http\(s\)|redirect to non-http\(s\)) URL$|unsupported protocol scheme`), "reason.bad_address"},
	{regexp.MustCompile(`lookup ([^\s:]+)[^:]*(?::\d+)?: no such host`), "reason.unknown_host"},
	{regexp.MustCompile(`tls: |x509: `), "reason.insecure"},
	{regexp.MustCompile(`(?i)timeout|timed out|deadline exceeded`), "reason.no_answer"},
	{regexp.MustCompile(`connection refused|no route to host|network is unreachable|server misbehaving`), "reason.unreachable"},
	{regexp.MustCompile(`connection reset|broken pipe|http2: |stream error|\bEOF$`), "reason.cut"},
	{regexp.MustCompile(`not a supported image: ([^;\s]+)`), "reason.not_image"},
	{regexp.MustCompile(`^file missing$`), "reason.file_missing"},
	{regexp.MustCompile(`^file unreadable: .*?([^:]+)$`), "reason.file_unreadable"},
	{regexp.MustCompile(`^file damaged or modified: (\d+) bytes instead of (\d+)$`), "reason.file_size"},
	{regexp.MustCompile(`^file damaged or modified: its content changed$`), "reason.file_changed"},
	{regexp.MustCompile(`^no (\S+) file in (.+): is the downloads disk mounted\?$`), "reason.no_marker"},
	{regexp.MustCompile(`(permission denied|read-only file system|input/output error|no space left on device)$`), "reason.folder"},
}

// reason tells why a download or a check failed, in the language of tr. It is the end of a sentence;
// capital makes it one of its own. A failure that is not known stays as it was written down, which
// is better than nothing.
func reason(tr *i18n.Translator, failure string) string {
	if picture, ok := strings.CutPrefix(failure, "image: "); ok {
		return tr.T("reason.image", reason(tr, picture))
	}
	for _, r := range reasons {
		if found := r.failure.FindStringSubmatch(failure); found != nil {
			args := make([]any, len(found)-1)
			for i, text := range found[1:] {
				args[i] = strings.TrimSpace(text)
			}
			return tr.T(r.key, args...)
		}
	}
	return failure
}

func capital(sentence string) string {
	first, size := utf8.DecodeRuneInString(sentence)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + sentence[size:]
}
