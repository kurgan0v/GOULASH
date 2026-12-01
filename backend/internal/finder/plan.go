package finder

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"goulash/internal/llm"
)

// Bounds of a plan: each query of the maps and of the web is paid.
const (
	maxPlanQueries = 3
	maxQueryLen    = 100
)

const planSystem = `Ты готовишь поисковые запросы, чтобы найти оптовых поставщиков товара для закупщика.

map_queries — 2–3 коротких запроса для поиска организаций в 2ГИС и Яндекс Картах, БЕЗ названия города (город задаётся отдельно).
Пиши так, как называются рубрики и компании на картах: сам товар с «оптом» и более широкая группа товаров с «оптом» или «производство».
Например, для «сыр моцарелла»: «сыр оптом», «молочная продукция оптом», «сыроварня».

web_queries — 2–3 запроса для веб-поиска с городом или регионом в правильном падеже:
первый — сайты производителей и оптовых поставщиков товара («сыр моцарелла оптом от производителя в Казани»),
второй — оптовые поставщики группы товаров в регионе,
третий — местные оптовые рынки и продовольственные базы, где работают поставщики этой группы («оптовый рынок продуктов Казань поставщики молочной продукции»).
Не пиши запросов, по которым находятся туризм, рецепты, новости или розничные магазины.

okved — 2–4 кода ОКВЭД2 в формате «10.51» или «46.33.1»: производство этой группы товаров и оптовая торговля ею.
Например, для сыра: «10.51» и «46.33»; для куриного филе: «10.12» и «46.32»; для бумажной упаковки: «17.21» и «46.76».`

var planSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["map_queries", "web_queries", "okved"],
  "properties": {
    "map_queries": {"type": "array", "items": {"type": "string"}},
    "web_queries": {"type": "array", "items": {"type": "string"}},
    "okved": {"type": "array", "items": {"type": "string"}}
  }
}`)

// plan is the queries one search sends to the maps and to the web.
type plan struct {
	MapQueries []string `json:"map_queries"`
	WebQueries []string `json:"web_queries"`
	OKVED      []string `json:"okved"`
}

var okvedCode = regexp.MustCompile(`^\d{2}\.\d{2}(\.\d{1,2})?$`)

// checkOKVED keeps up to four well-formed activity codes.
func checkOKVED(codes []string) []string {
	var out []string
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if okvedCode.MatchString(c) && !slices.Contains(out, c) && len(out) < 4 {
			out = append(out, c)
		}
	}
	return out
}

// fallbackPlan is used when the model cannot plan: the product itself, on the maps and the web.
func fallbackPlan(category, region string) plan {
	return plan{
		MapQueries: []string{category + " оптом", category + " поставщик"},
		WebQueries: []string{category + " оптом от производителя " + region, category + " оптом поставщик " + region + " прайс"},
	}
}

func planRequest(category, region string) llm.Request {
	return llm.Request{
		System: planSystem, User: fmt.Sprintf("Товар: «%s». Город или регион: «%s».", category, region),
		Name: "plan", Schema: planSchema, MaxTokens: 400,
	}
}

// checkQueries cleans the model's queries and keeps at most maxPlanQueries plausible ones.
func checkQueries(qs []string) []string {
	var out []string
	for _, q := range qs {
		q = clean(q, maxQueryLen)
		if q == "" || !containsLetter(q) || slices.Contains(out, q) || len(out) == maxPlanQueries {
			continue
		}
		out = append(out, q)
	}
	return out
}

func containsLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// makePlan asks the model for the queries, falling back to the fixed ones for a part it fails.
func (r *run) makePlan(ctx context.Context) plan {
	fallback := fallbackPlan(r.s.Category, r.s.Region)
	var p plan
	usage, err := r.Model.JSON(ctx, planRequest(r.s.Category, r.s.Region), &p)
	r.spent.model(usage)
	if err != nil {
		r.log.Warn("planning the queries", "err", err)
		p = plan{}
	}
	out := plan{MapQueries: checkQueries(p.MapQueries), WebQueries: checkQueries(p.WebQueries), OKVED: checkOKVED(p.OKVED)}
	if len(out.MapQueries) == 0 {
		out.MapQueries = fallback.MapQueries
	}
	if len(out.WebQueries) == 0 {
		out.WebQueries = fallback.WebQueries
	}
	r.journal.add(ctx, EventPlan, planEvent{MapQueries: out.MapQueries, WebQueries: out.WebQueries, OKVED: out.OKVED, CostUSD: usage.Cost})
	return out
}
