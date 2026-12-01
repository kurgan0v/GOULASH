package storage_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"goulash/internal/storage"
	"goulash/internal/storage/storagetest"
	"goulash/internal/supplier"
)

func TestMain(m *testing.M) { os.Exit(storagetest.Run(m)) }

func allow(context.Context, storage.HitFunc) error { return nil }

func TestStartOrJoinPaysForAQueryOnce(t *testing.T) {
	db := storagetest.DB(t)
	key := storagetest.UniqueKey(t)
	fresh := time.Now().Add(-24 * time.Hour)

	const visitors = 8
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		started int
		ids     = map[string]bool{}
	)
	for range visitors {
		wg.Go(func() {
			s, isNew, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), key, "сыр", "Казань", fresh, allow)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			ids[s.ID] = true
			if isNew {
				started++
			}
		})
	}
	wg.Wait()
	if started != 1 || len(ids) != 1 {
		t.Errorf("%d visitors started %d searches with %d IDs, want one", visitors, started, len(ids))
	}
}

func TestAFailedOrStaleSearchIsNotJoined(t *testing.T) {
	db := storagetest.DB(t)
	key := storagetest.UniqueKey(t)
	v := storagetest.NewVisitor(t)
	first, _, err := db.StartOrJoin(t.Context(), v, key, "сыр", "Казань", time.Now().Add(-time.Hour), allow)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Fail(t.Context(), first.ID, "sources_unavailable", storage.Costs{}); err != nil {
		t.Fatal(err)
	}
	second, started, err := db.StartOrJoin(t.Context(), v, key, "сыр", "Казань", time.Now().Add(-time.Hour), allow)
	if err != nil || !started || second.ID == first.ID {
		t.Fatalf("after a failure: %v, started %v, same ID %v", err, started, second.ID == first.ID)
	}
	third, started, err := db.StartOrJoin(t.Context(), v, key, "сыр", "Казань", time.Now().Add(time.Minute), allow)
	if err != nil || !started || third.ID == second.ID {
		t.Fatalf("after the fresh window: %v, started %v", err, started)
	}
}

func TestFinishedSearchAndShortlist(t *testing.T) {
	db := storagetest.DB(t)
	v, other := storagetest.NewVisitor(t), storagetest.NewVisitor(t)
	s, _, err := db.StartOrJoin(t.Context(), v, storagetest.UniqueKey(t), "упаковка", "Москва", time.Now().Add(-time.Hour), allow)
	if err != nil {
		t.Fatal(err)
	}
	ranked := []supplier.Ranked{
		{Card: supplier.Card{Name: "Первый", Phones: []string{"+74951234567"}}, Score: 80},
		{Card: supplier.Card{Name: "Второй"}, Score: 20},
	}
	advice := &supplier.Advice{Summary: "Начните с первого", Picks: []supplier.Pick{{Position: 1, Why: "есть телефон"}}}
	if err := db.Finish(t.Context(), s.ID, ranked, advice, nil, storage.Costs{ModelUSD: 0.0123}); err != nil {
		t.Fatal(err)
	}
	if err := db.Finish(t.Context(), s.ID, ranked, advice, nil, storage.Costs{}); err == nil {
		t.Error("a search was finished twice")
	}

	got, err := db.GetSearch(t.Context(), s.ID)
	if err != nil || got.Status != storage.Done || got.Advice == nil || got.Advice.Summary != advice.Summary {
		t.Fatalf("search %+v, %v", got, err)
	}
	list, err := db.Suppliers(t.Context(), v, s.ID)
	if err != nil || len(list) != 2 || list[0].Name != "Первый" || list[0].Phones[0] != "+74951234567" {
		t.Fatalf("suppliers %+v, %v", list, err)
	}

	const note = "Позвонить в понедельник"
	if _, err := db.Save(t.Context(), v, list[0].ID, storage.Contacted, note); err != nil {
		t.Fatal(err)
	}
	mine, err := db.Suppliers(t.Context(), v, s.ID)
	if err != nil || mine[0].Saved == nil || mine[0].Saved.Note != note || mine[1].Saved != nil {
		t.Fatalf("own view %+v, %v", mine, err)
	}
	theirs, err := db.Suppliers(t.Context(), other, s.ID)
	if err != nil || theirs[0].Saved != nil {
		t.Fatal("another visitor sees the note")
	}
	short, err := db.Shortlist(t.Context(), v, 50)
	if err != nil || len(short) != 1 || short[0].Category != "упаковка" || short[0].Saved.Status != storage.Contacted {
		t.Fatalf("shortlist %+v, %v", short, err)
	}
	if err := db.Unsave(t.Context(), v, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if short, _ := db.Shortlist(t.Context(), v, 50); len(short) != 0 {
		t.Error("the supplier stayed on the shortlist")
	}
}

func TestStartOrJoinAsksAdmitOnlyForANewSearch(t *testing.T) {
	db := storagetest.DB(t)
	key := storagetest.UniqueKey(t)
	errBudget := errors.New("budget")
	refuse := func(context.Context, storage.HitFunc) error { return errBudget }
	if _, _, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), key, "сыр", "Казань", time.Now().Add(-time.Hour), refuse); !errors.Is(err, errBudget) {
		t.Fatalf("err = %v, want the refusal", err)
	}
	if _, started, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), key, "сыр", "Казань", time.Now().Add(-time.Hour), allow); err != nil || !started {
		t.Fatalf("the refused search was stored: started %v, %v", started, err)
	}
	if _, started, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), key, "сыр", "Казань", time.Now().Add(-time.Hour), refuse); err != nil || started {
		t.Errorf("joining a running search was refused: started %v, %v", started, err)
	}
}

func TestSaveUnknownSupplier(t *testing.T) {
	db := storagetest.DB(t)
	_, err := db.Save(t.Context(), storagetest.NewVisitor(t), "00000000-0000-0000-0000-000000000000", storage.New, "")
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestHistoryIsPerVisitor(t *testing.T) {
	db := storagetest.DB(t)
	v, other := storagetest.NewVisitor(t), storagetest.NewVisitor(t)
	if _, _, err := db.StartOrJoin(t.Context(), v, storagetest.UniqueKey(t), "мука", "Самара", time.Now(), allow); err != nil {
		t.Fatal(err)
	}
	if h, err := db.History(t.Context(), v, 10); err != nil || len(h) != 1 || h[0].Category != "мука" {
		t.Errorf("history %+v, %v", h, err)
	}
	if h, err := db.History(t.Context(), other, 10); err != nil || len(h) != 0 {
		t.Errorf("another visitor's history %+v, %v", h, err)
	}
}

func TestHitCountsInAWindow(t *testing.T) {
	db := storagetest.DB(t)
	key := storagetest.UniqueKey(t)
	for want := 1; want <= 3; want++ {
		c, err := db.Hit(t.Context(), key, time.Hour)
		if err != nil || c.Hits != want || c.RetryAfter <= 0 || c.RetryAfter > time.Hour {
			t.Fatalf("hit %d: %+v, %v", want, c, err)
		}
	}

	short := storagetest.UniqueKey(t) + "short"
	if _, err := db.Hit(t.Context(), short, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond) // the window is on the database clock
	if c, err := db.Hit(t.Context(), short, time.Hour); err != nil || c.Hits != 1 {
		t.Errorf("after the window passed: %+v, %v; want a new window", c, err)
	}
}

func TestEventsResumeAfterTheLastSeenID(t *testing.T) {
	db := storagetest.DB(t)
	s, _, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), storagetest.UniqueKey(t), "сыр", "Казань", time.Now(), allow)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := db.AddEvent(t.Context(), s.ID, "stage", map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := db.Events(t.Context(), s.ID, 0, 10)
	if err != nil || len(all) != 3 || string(all[0].Data) != `{"n": 0}` {
		t.Fatalf("events %+v, %v", all, err)
	}
	rest, err := db.Events(t.Context(), s.ID, all[0].ID, 10)
	if err != nil || len(rest) != 2 || rest[0].ID != all[1].ID {
		t.Errorf("after the first: %+v, %v", rest, err)
	}
	if page, _ := db.Events(t.Context(), s.ID, 0, 1); len(page) != 1 {
		t.Errorf("limit ignored: %d", len(page))
	}
}

func TestFinishStoresTheCostsByService(t *testing.T) {
	db := storagetest.DB(t)
	s, _, err := db.StartOrJoin(t.Context(), storagetest.NewVisitor(t), storagetest.UniqueKey(t), "сыр", "Казань", time.Now(), allow)
	if err != nil {
		t.Fatal(err)
	}
	costs := storage.Costs{ModelUSD: 0.02, MapsUSD: 0.016, WebUSD: 0.04}
	if err := db.Finish(t.Context(), s.ID, nil, nil, nil, costs); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetSearch(t.Context(), s.ID)
	if err != nil || got.Costs != costs {
		t.Errorf("costs %+v, %v", got.Costs, err)
	}
}

func TestManyNewSearchesAtOnceDoNotExhaustThePool(t *testing.T) {
	db := storagetest.DB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// More searches than the test pool has connections, each counting a limit while it decides.
	const searches = 24
	var wg sync.WaitGroup
	errs := make(chan error, searches)
	for i := range searches {
		wg.Go(func() {
			admit := func(ctx context.Context, hit storage.HitFunc) error {
				_, err := hit(ctx, fmt.Sprintf("%s:%d", storagetest.UniqueKey(t), i), time.Hour)
				return err
			}
			_, _, err := db.StartOrJoin(ctx, storagetest.NewVisitor(t), storagetest.UniqueKey(t), "сыр", "Казань", time.Now(), admit)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a search failed: %v", err)
		}
	}
}
