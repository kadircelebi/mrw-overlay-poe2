package filter

import (
	"fmt"
	"testing"

	"poe2filter/internal/i18n"
)

func TestSectionCodeInEveryLanguage(t *testing.T) {
	was := i18n.Current()
	defer i18n.Set(was)
	cfg := Config{ItemGroups: []ItemGroup{{Name: "1 Divine"}, {Name: "1 Divine plus"}, {Name: "Currency"}}}
	for _, l := range []i18n.Lang{i18n.EN, i18n.TR, i18n.RU, i18n.ZH} {
		i18n.Set(l)
		for title, want := range map[string][2]string{
			fmt.Sprintf(i18n.T("filter.sec.valueTier"), "1 DIVINE PLUS", 1.0, "divine", 300.0): {"value", "1 Divine plus"},
			fmt.Sprintf(i18n.T("filter.sec.userShow"), "CURRENCY"):                             {"group", "Currency"},
			fmt.Sprintf(i18n.T("filter.sec.userStack"), "CURRENCY", 10):                        {"group", "Currency"},
			fmt.Sprintf(i18n.T("filter.sec.userHide"), "CURRENCY"):                             {"groupHidden", "Currency"},
			fmt.Sprintf(i18n.T("filter.sec.below"), "HIDE"):                                    {"cheap", ""},
			fmt.Sprintf(i18n.T("filter.sec.t5rare"), "5+"):                                     {"rare", ""},
			i18n.T("filter.sec.hiddenHard"):                                                    {"hidden", ""},
			i18n.T("filter.sec.hiddenCheap"):                                                   {"hiddenCheap", ""},
			i18n.T("filter.sec.except"):                                                        {"exceptional", ""},
			i18n.T("filter.sec.exotic"):                                                        {"exotic", ""},
			hideRestSection:                                                                    {"gear", ""},
			"Jewellery - Endgame":                                                              {"", ""},
		} {
			if code, group := cfg.SectionCode(title); code != want[0] || group != want[1] {
				t.Errorf("%s: %q = %q %q, want %q %q", l, title, code, group, want[0], want[1])
			}
		}
		for _, s := range sectionCodes {
			if code, _ := cfg.SectionCode(i18n.T(s.key)); code != s.code {
				t.Errorf("%s: %s reads as %q, want %q", l, s.key, code, s.code)
			}
		}
	}
}
