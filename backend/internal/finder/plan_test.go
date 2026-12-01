package finder

import (
	"slices"
	"strings"
	"testing"
)

func TestCheckQueriesKeepsAFewCleanOnes(t *testing.T) {
	got := checkQueries([]string{"  сыр   оптом ", "сыр оптом", "", "1234", strings.Repeat("молоко ", 40), "сыроварня", "лишний"})
	if len(got) != maxPlanQueries || got[0] != "сыр оптом" || got[2] != "сыроварня" {
		t.Errorf("queries %q", got)
	}
	for _, q := range got {
		if len([]rune(q)) > maxQueryLen {
			t.Errorf("a query of %d characters", len([]rune(q)))
		}
	}
}

func TestRunUsesThePlanOfTheModel(t *testing.T) {
	maps, web, model := goodSources()
	model.plan = &plan{MapQueries: []string{"сыр оптом", "молочная продукция оптом"}, WebQueries: []string{"оптовый рынок продуктов Казань"}}
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)
	p := store.of(EventPlan)
	if len(p) != 1 || !slices.Equal(p[0].(planEvent).MapQueries, model.plan.MapQueries) {
		t.Errorf("plan events %v", p)
	}
}

func TestRunFallsBackWhenThePlanIsEmpty(t *testing.T) {
	maps, web, model := goodSources()
	model.plan = &plan{}
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)
	want := fallbackPlan(search.Category, search.Region)
	if p := store.of(EventPlan); len(p) != 1 || !slices.Equal(p[0].(planEvent).WebQueries, want.WebQueries) {
		t.Errorf("plan events %v", p)
	}
}
