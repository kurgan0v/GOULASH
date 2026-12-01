package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"goulash/internal/storage"
	"goulash/internal/supplier"
)

// contractPath is the contract the web interface generates its types from.
const contractPath = "../../../api/openapi.yaml"

var contract struct {
	once sync.Once
	doc  *openapi3.T
	err  error
}

func loadContract(t *testing.T) *openapi3.T {
	t.Helper()
	contract.once.Do(func() {
		loader := openapi3.NewLoader()
		contract.doc, contract.err = loader.LoadFromFile(contractPath)
		if contract.err == nil {
			contract.err = contract.doc.Validate(loader.Context)
		}
	})
	if contract.err != nil {
		t.Fatalf("loading %s: %v", contractPath, contract.err)
	}
	return contract.doc
}

// conforms checks an answer against the schema the contract gives for it.
func conforms(t *testing.T, method, path string, w *httptest.ResponseRecorder) {
	t.Helper()
	doc := loadContract(t)
	item := doc.Paths.Find(path)
	if item == nil {
		t.Fatalf("the contract has no path %s", path)
	}
	op := item.GetOperation(method)
	if op == nil {
		t.Fatalf("the contract has no %s %s", method, path)
	}
	resp := op.Responses.Status(w.Code)
	if resp == nil {
		resp = op.Responses.Default()
	}
	if resp == nil {
		t.Fatalf("%s %s: status %d is not in the contract", method, path, w.Code)
	}
	media := resp.Value.Content.Get("application/json")
	if media == nil {
		if w.Body.Len() > 0 {
			t.Errorf("%s %s: a body where the contract has none", method, path)
		}
		return
	}
	var value any
	if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if err := media.Schema.Value.VisitJSON(value, openapi3.EnableJSONSchema2020()); err != nil {
		t.Errorf("%s %s %d does not match the contract: %v\n%s", method, path, w.Code, err, w.Body.String())
	}
}

func TestAnswersMatchTheContract(t *testing.T) {
	e := newEnv(t, 100)
	c := e.client()

	w := c.do(http.MethodPost, "/api/searches", searchBody(uniqueCategory()))
	conforms(t, http.MethodPost, "/searches", w)
	id := decode[searchAnswer](t, w).Search.ID

	card := supplier.Card{
		Name: "Сыроварня", Summary: "Производитель сыров", Kind: supplier.Manufacturer, Products: []string{"моцарелла"},
		Website: "https://syr.ru", Phones: []string{"+78432000000"}, Emails: []string{"opt@syr.ru"}, INN: "7707083893",
		ServesRegion: supplier.Yes, MinOrder: "от 20 кг", Certificates: []string{"ХАССП"},
		Rating:  &supplier.Rating{Value: 4.8, Reviews: 25, Source: "2gis"},
		Company: &supplier.Company{Name: "ООО Сыроварня", INN: "7707083893", Status: supplier.Active, RegisteredAt: time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), RevenueRUB: 75_897_000, RevenueYear: 2025},
		Sources: []supplier.Source{{URL: "https://2gis.ru/kazan/firm/1", Title: "Сыроварня", Kind: supplier.Maps2GIS}},
	}
	advice := &supplier.Advice{Summary: "Начните с сыроварни", Picks: []supplier.Pick{{Position: 1, Why: "производитель"}}}
	if err := e.db.Finish(t.Context(), id, []supplier.Ranked{supplier.Score(card, time.Now())}, advice, []supplier.RegistryEntry{{Name: `ООО "АГАТ"`, INN: "1655409942", OKVED: "46.33.1", RevenueRUB: 120_000_000, RevenueYear: 2025}}, storage.Costs{ModelUSD: 0.01, MapsUSD: 0.02, WebUSD: 0.03}); err != nil {
		t.Fatal(err)
	}

	w = c.do(http.MethodGet, "/api/searches/"+id, "")
	conforms(t, http.MethodGet, "/searches/{id}", w)
	supplierID := decode[struct {
		Suppliers []struct{ ID string } `json:"suppliers"`
	}](t, w).Suppliers[0].ID

	conforms(t, http.MethodGet, "/searches", c.do(http.MethodGet, "/api/searches", ""))
	conforms(t, http.MethodPut, "/shortlist/{id}", c.do(http.MethodPut, "/api/shortlist/"+supplierID, `{"status":"negotiating","note":"Цена ок"}`))
	conforms(t, http.MethodGet, "/shortlist", c.do(http.MethodGet, "/api/shortlist", ""))
	conforms(t, http.MethodGet, "/searches/{id}", c.do(http.MethodGet, "/api/searches/"+id, ""))
	conforms(t, http.MethodDelete, "/shortlist/{id}", c.do(http.MethodDelete, "/api/shortlist/"+supplierID, ""))
	conforms(t, http.MethodGet, "/searches/{id}", c.do(http.MethodGet, "/api/searches/00000000-0000-0000-0000-000000000000", ""))
	conforms(t, http.MethodPost, "/searches", c.do(http.MethodPost, "/api/searches", `{"category":"<b>","region":"x"}`))
	conforms(t, http.MethodGet, "/health", c.do(http.MethodGet, "/api/health", ""))
}
