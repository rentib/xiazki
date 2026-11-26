// Package marc holds helpers shared by sources that use MARC conventions.
package marc

// languages maps MARC language codes to ISO 639-1, for the common ones.
var languages = map[string]string{
	"eng": "en", "pol": "pl", "ger": "de", "fre": "fr", "spa": "es", "ita": "it",
	"rus": "ru", "jpn": "ja", "chi": "zh", "por": "pt", "dut": "nl", "swe": "sv",
	"cze": "cs", "ukr": "uk", "kor": "ko", "ara": "ar", "heb": "he", "tur": "tr",
}

// Language returns the ISO 639-1 code for a MARC language code, or the code
// unchanged when it is not a known one.
func Language(code string) string {
	if iso, ok := languages[code]; ok {
		return iso
	}
	return code
}
