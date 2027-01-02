package cash

import (
	"github.com/gadevsbr/tino/internal/assistente/utils"
	"regexp"
)

var voidCashRE = regexp.MustCompile(`\b(?:exclusao|exclusoes|excluid[ao]s?|cancelad[ao]s?|removid[ao]s?|deleted|cancelled|canceled|removed)\b`)

// ExcludedLabel identifies voided records, not refunds or cancellation fees.
func ExcludedLabel(label string) bool {
	t := utils.Normalize(label)
	return voidCashRE.MatchString(t) || t == "cancelamentos" || t == "cancelamento"
}
