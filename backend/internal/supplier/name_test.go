package supplier

import "testing"

func TestCompanyNameMatchesTheMapAndTheRegister(t *testing.T) {
	pairs := [][2]string{
		{"Вамин Татарстан, компания", `ООО "ПО "ВАМИН ТАТАРСТАН"`},
		{"Молочный двор", "ООО «Молочный Двор»"},
		{"Сыроварня-Ёлки", `АО "Сыроварня Елки"`},
	}
	for _, p := range pairs {
		if a, b := CompanyName(p[0]), CompanyName(p[1]); a != b || a == "" {
			t.Errorf("%q → %q, %q → %q", p[0], a, p[1], b)
		}
	}
	if CompanyName("Молочный двор") == CompanyName("Молочный двор Плюс") {
		t.Error("different companies match")
	}
}

func TestSameCompany(t *testing.T) {
	for _, p := range [][2]string{{"Сыроварня Казань", `ООО "СЫРОВАРНЯ"`}, {"Вамин Татарстан, компания", `ООО "ПО "ВАМИН ТАТАРСТАН"`}} {
		if !SameCompany(p[0], p[1]) {
			t.Errorf("%q and %q do not match", p[0], p[1])
		}
	}
	for _, p := range [][2]string{{"Сыроварня у дома", `ПАО "СБЕРБАНК"`}, {"Сыр", `ООО "СЫРНЫЙ ДВОР"`}, {"", "ООО"}} {
		if SameCompany(p[0], p[1]) {
			t.Errorf("%q and %q match", p[0], p[1])
		}
	}
}
