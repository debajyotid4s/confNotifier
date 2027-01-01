// The short name and the code of a conference.
package conf

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var pageSuffixRe = regexp.MustCompile(`\.[a-z]{3,5}$`)

// departments are first labels of faculty websites. They name a department, not
// the conference it announces.
var departments = []string{
	"arch", "bba", "bio", "biology", "business", "chem", "chemistry", "civil", "csa", "cse", "csit",
	"ece", "economics", "eee", "english", "esdm", "geology", "ipe", "iit", "law", "math", "mba",
	"mpe", "mse", "pharmacy", "phy", "physics", "pme", "science", "soe", "sps", "stat", "textile", "urp",
}

// ShortName is the short name of a conference: the one in its title, else the one
// in the address of its website, else the words of its title.
func ShortName(title, website string) string {
	if acronym := AcronymFromTitle(title); acronym != "" {
		return strings.ToLower(acronym)
	}
	if name := nameInAddress(website); name != "" {
		return name
	}
	return TitleKey(title)
}

// nameInAddress finds a conference's short name in a web address:
// icmiee.kuet.ac.bd, icche-buet.com/2027, csa.ru.ac.bd/icrpset/2026.
func nameInAddress(website string) string {
	u := parseSimpleURL(website)
	if u == nil {
		return ""
	}
	labels := HostLabels(u.Host)
	if len(labels) == 0 {
		return ""
	}
	host, _, _ := strings.Cut(labels[0], "-")
	host = yearSuffixRe.ReplaceAllString(host, "")
	path := strings.FieldsFunc(strings.ToLower(u.Path), func(r rune) bool { return r == '/' })
	for _, part := range append([]string{host}, path...) {
		part = yearSuffixRe.ReplaceAllString(pageSuffixRe.ReplaceAllString(part, ""), "")
		if !isGeneralWord(part) && (containsString(KnownAcronyms, part) || LabelLooksLikeConference(part)) {
			return part
		}
	}
	// A host of its own below a university's, such as efast.pust.ac.bd.
	if len(labels) > 1 && len(path) == 0 && len(host) >= 3 && !isGeneralWord(host) {
		return host
	}
	return ""
}

func isGeneralWord(s string) bool {
	return s == "cfp" || containsString(EventWords, s) || containsString(InfraLabels, s) || containsString(departments, s)
}

// ConferenceCode names one conference, such as "icps:2026:321123": short name, year
// and its number. The number alone is unique; the rest is for the reader, so a code
// stays as it is when the conference is postponed.
func ConferenceCode(title, website string, dateStart time.Time, deadlines []time.Time, number int) string {
	name := ShortName(title, website)
	if name == "" {
		name = "conf"
	}
	year := "tba"
	if y := EditionYear(title, website, dateStart, deadlines); y != 0 {
		year = strconv.Itoa(y)
	}
	return name + ":" + year + ":" + strconv.Itoa(number)
}
