package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "transactions.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store, path
}

func doRequest(t *testing.T, mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	store, _ := newTestStore(t)
	rec := doRequest(t, buildMux(store), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
}

func TestListSeeds(t *testing.T) {
	store, _ := newTestStore(t)
	rec := doRequest(t, buildMux(store), http.MethodGet, "/transactions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list []Transaction
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 5 {
		t.Fatalf("got %d seed transactions, want 5", len(list))
	}
}

func TestGetAnd404(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodGet, "/transactions/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/transactions/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing transaction status = %d, want 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/transactions/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id status = %d, want 400", rec.Code)
	}
}

func TestCreateAndPersistence(t *testing.T) {
	store, path := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodPost, "/transactions",
		`{"type":"expense","amount":500,"category":"Food","wallet":"Cash","date":"2026-12-03","note":"lunch"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body.String())
	}
	var created Transaction
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.ID != 6 {
		t.Fatalf("created id = %d, want 6", created.ID)
	}

	// Reload from the same file: the new transaction must still be there.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, found := reloaded.Get(6); !found {
		t.Fatal("transaction was not saved to disk")
	}
}

func TestCreateValidation(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	cases := []string{
		`{"type":"expense","amount":0,"category":"Food","wallet":"Cash","date":"2026-12-03"}`,
		`{"type":"expense","amount":-10,"category":"Food","wallet":"Cash","date":"2026-12-03"}`,
		`{"type":"gift","amount":10,"category":"Food","wallet":"Cash","date":"2026-12-03"}`,
		`{"type":"expense","amount":10,"category":"","wallet":"Cash","date":"2026-12-03"}`,
		`{"type":"expense","amount":10,"category":"Food","wallet":"","date":"2026-12-03"}`,
		`{"type":"expense","amount":10,"category":"Food","wallet":"Cash","date":"03-12-2026"}`,
		`{bad json`,
	}
	for _, body := range cases {
		rec := doRequest(t, mux, http.MethodPost, "/transactions", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, want 400", body, rec.Code)
		}
	}
}

func TestUpdateAndDelete(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodPut, "/transactions/3",
		`{"type":"expense","amount":4000,"category":"Food","wallet":"Cash","date":"2026-12-02","note":"shopping, cheaper"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPut, "/transactions/999",
		`{"type":"expense","amount":4000,"category":"Food","wallet":"Cash","date":"2026-12-02"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("update missing status = %d, want 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodDelete, "/transactions/5", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/transactions/5", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted transaction still found, status = %d", rec.Code)
	}
}

func TestSummary(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodGet, "/summary?month=2026-12", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("summary status = %d", rec.Code)
	}
	var summary Summary
	if err := json.NewDecoder(rec.Body).Decode(&summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if summary.TotalIncome != 45000 {
		t.Fatalf("income = %v, want 45000", summary.TotalIncome)
	}
	if summary.TotalExpense != 18800 {
		t.Fatalf("expense = %v, want 18800", summary.TotalExpense)
	}
	if summary.Balance != 26200 {
		t.Fatalf("balance = %v, want 26200", summary.Balance)
	}
	if summary.TransactionCount != 5 {
		t.Fatalf("count = %d, want 5", summary.TransactionCount)
	}
	// Food spent 5300 of a 6000 budget: not over. Rent spent 12000 of 12000: not over.
	for _, c := range summary.ByCategory {
		if c.Category == "Food" && (c.Spent != 5300 || c.Over) {
			t.Fatalf("Food = %+v, want spent 5300, not over", c)
		}
		if c.Category == "Rent" && (c.Spent != 12000 || c.Over) {
			t.Fatalf("Rent = %+v, want spent 12000, not over", c)
		}
	}
	rec = doRequest(t, mux, http.MethodGet, "/summary?month=2026-13", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad month status = %d, want 400", rec.Code)
	}
}

func TestWallets(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodGet, "/wallets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("wallets status = %d", rec.Code)
	}
	var wallets []Wallet
	if err := json.NewDecoder(rec.Body).Decode(&wallets); err != nil {
		t.Fatalf("decode wallets: %v", err)
	}
	byName := map[string]float64{}
	for _, w := range wallets {
		byName[w.Name] = w.Balance
	}
	// Bank: 45000 in, 12000 out = 33000. Cash: 0 in, 6800 out = -6800.
	if byName["Bank"] != 33000 {
		t.Fatalf("Bank balance = %v, want 33000", byName["Bank"])
	}
	if byName["Cash"] != -6800 {
		t.Fatalf("Cash balance = %v, want -6800", byName["Cash"])
	}
}

func TestBudgets(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)

	// Add a budget, then spend over it, and the summary must flag it.
	rec := doRequest(t, mux, http.MethodPost, "/budgets", `{"category":"Coffee","monthly_limit":500}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create budget status = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPost, "/transactions",
		`{"type":"expense","amount":700,"category":"Coffee","wallet":"Cash","date":"2026-12-03","note":"too much coffee"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create coffee expense status = %d", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/summary?month=2026-12", "")
	var summary Summary
	if err := json.NewDecoder(rec.Body).Decode(&summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	found := false
	for _, c := range summary.ByCategory {
		if c.Category == "Coffee" {
			found = true
			if c.Spent != 700 || c.Budget != 500 || !c.Over {
				t.Fatalf("Coffee = %+v, want spent 700, budget 500, over", c)
			}
		}
	}
	if !found {
		t.Fatal("Coffee missing from summary")
	}

	// Bad budget, and delete.
	rec = doRequest(t, mux, http.MethodPost, "/budgets", `{"category":"","monthly_limit":500}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty budget category status = %d, want 400", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodDelete, "/budgets/Coffee", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete budget status = %d, want 204", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodDelete, "/budgets/Coffee", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing budget status = %d, want 404", rec.Code)
	}
}

func TestSearchFilters(t *testing.T) {
	store, _ := newTestStore(t)
	mux := buildMux(store)
	rec := doRequest(t, mux, http.MethodGet, "/transactions?type=income", "")
	var list []Transaction
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 || list[0].Category != "Salary" {
		t.Fatalf("income filter gave %+v, want only Salary", list)
	}
	rec = doRequest(t, mux, http.MethodGet, "/transactions?q=coffee", "")
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("q=coffee gave %d, want 1", len(list))
	}
}
