package finder

import (
	"encoding/json"
	"fmt"
	"strings"

	"goulash/internal/llm"
	"goulash/internal/supplier"
)

// adviceTop is how many of the best suppliers the advice weighs.
const adviceTop = 10

const adviceSystem = `Ты помогаешь закупщику решить, с кем из найденных поставщиков связаться в первую очередь.
Тебе дан список поставщиков с номерами позиций и собранными фактами. Выбери до трёх, кому стоит написать первыми, и коротко объясни почему,
опираясь только на факты из списка: регион, тип компании, минимальный заказ, цены, сертификаты, доставка, статус в реестре, рейтинг, наличие контактов.
В summary — два-три предложения общего вывода по рынку: что видно по найденным поставщикам и на что обратить внимание при первом звонке.
Пиши по-русски, просто и конкретно. Не придумывай фактов, которых нет в списке.`

var adviceSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["summary", "picks"],
  "properties": {
    "summary": {"type": "string"},
    "picks": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["position", "why"],
        "properties": {"position": {"type": "integer"}, "why": {"type": "string"}}
      }
    }
  }
}`)

// adviceFacts is what the model sees about one ranked supplier.
type adviceFacts struct {
	Position     int      `json:"position"`
	Name         string   `json:"name"`
	Score        int      `json:"score"`
	Kind         string   `json:"kind"`
	ServesRegion string   `json:"serves_region"`
	MinOrder     string   `json:"min_order,omitempty"`
	Price        string   `json:"price,omitempty"`
	Certificates []string `json:"certificates,omitempty"`
	Delivery     string   `json:"delivery,omitempty"`
	Company      string   `json:"register_status,omitempty"`
	Rating       string   `json:"rating,omitempty"`
	HasPhone     bool     `json:"has_phone"`
	HasEmail     bool     `json:"has_email"`
}

func adviceRequest(ranked []supplier.Ranked, category, region string) llm.Request {
	var lines []string
	for i, r := range ranked[:min(len(ranked), adviceTop)] {
		f := adviceFacts{
			Position: i + 1, Name: r.Name, Score: r.Score, Kind: string(r.Kind), ServesRegion: string(r.ServesRegion),
			MinOrder: r.MinOrder, Price: r.Price, Certificates: r.Certificates, Delivery: r.Delivery,
			HasPhone: len(r.Phones) > 0, HasEmail: len(r.Emails) > 0,
		}
		if r.Company != nil {
			f.Company = fmt.Sprintf("%s, зарегистрирована %s", r.Company.Status, r.Company.RegisteredAt.Format("2006"))
		}
		if r.Rating != nil {
			f.Rating = fmt.Sprintf("%.1f (%d отзывов)", r.Rating.Value, r.Rating.Reviews)
		}
		b, _ := json.Marshal(f)
		lines = append(lines, string(b))
	}
	user := fmt.Sprintf("Категория «%s», регион «%s».\nПоставщики:\n%s", category, region, strings.Join(lines, "\n"))
	return llm.Request{System: adviceSystem, User: user, Name: "advice", Schema: adviceSchema, MaxTokens: 1200}
}

// checkAdvice keeps the picks that name a supplier of the list, each once, at most three.
func checkAdvice(a supplier.Advice, n int) *supplier.Advice {
	out := &supplier.Advice{Summary: clean(a.Summary, 800), Picks: []supplier.Pick{}}
	seen := map[int]bool{}
	for _, p := range a.Picks {
		if p.Position < 1 || p.Position > min(n, adviceTop) || seen[p.Position] || len(out.Picks) == 3 {
			continue
		}
		seen[p.Position] = true
		out.Picks = append(out.Picks, supplier.Pick{Position: p.Position, Why: clean(p.Why, maxSummary)})
	}
	if out.Summary == "" && len(out.Picks) == 0 {
		return nil
	}
	return out
}
