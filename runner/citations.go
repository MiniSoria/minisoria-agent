package runner

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	numericClaimPattern = regexp.MustCompile(`\$[\d,]+(?:\.\d+)?[MBK]?|[\d,]+(?:\.\d+)?%|[\d,]{4,}(?:\.\d+)?`)
	markerPattern       = regexp.MustCompile(`\[(\d+)\]`)
)

// ValidateCitations ensures citation markers are valid and financial numeric claims are cited.
func ValidateCitations(answer string, citations []Citation) (string, bool) {
	if answer == "" {
		return insufficientEvidenceMsg, true
	}

	citationByIndex := make(map[int]Citation, len(citations))
	for _, c := range citations {
		citationByIndex[c.Index] = c
	}

	markers := markerPattern.FindAllStringSubmatch(answer, -1)
	for _, m := range markers {
		idx, _ := strconv.Atoi(m[1])
		c, ok := citationByIndex[idx]
		if !ok || (c.FactID == "" && c.SourceID == "") {
			return insufficientEvidenceMsg, true
		}
	}

	stripped := markerPattern.ReplaceAllString(answer, "")
	stripped = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`).ReplaceAllString(stripped, "")

	if numericClaimPattern.MatchString(stripped) {
		if len(markers) == 0 {
			return insufficientEvidenceMsg, true
		}
	}

	return answer, false
}

func appendCitation(citations []Citation, factID, sourceID, documentID, title string, page *int, publishedAt string) []Citation {
	idx := len(citations) + 1
	return append(citations, Citation{
		Index:       idx,
		FactID:      factID,
		SourceID:    sourceID,
		DocumentID:  documentID,
		Title:       title,
		Page:        page,
		PublishedAt: publishedAt,
	})
}

func lastCitationIndex(citations []Citation) int {
	if len(citations) == 0 {
		return 0
	}
	return citations[len(citations)-1].Index
}

func formatValue(value float64, unit string) string {
	if unit == "USD" || unit == "usd" || unit == "$" {
		if value >= 1_000_000_000 {
			return fmt.Sprintf("$%.2fB", value/1_000_000_000)
		}
		if value >= 1_000_000 {
			return fmt.Sprintf("$%.1fM", value/1_000_000)
		}
		return fmt.Sprintf("$%.0f", value)
	}
	if unit == "percent" || unit == "%" || strings.HasSuffix(unit, "_pct") {
		return fmt.Sprintf("%.1f%%", value*100)
	}
	if unit != "" {
		return fmt.Sprintf("%.2f %s", value, unit)
	}
	return fmt.Sprintf("%.2f", value)
}
