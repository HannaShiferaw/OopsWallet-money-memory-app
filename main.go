package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9021"
	}
	dataFile := os.Getenv("TRANSACTIONS_FILE")
	if dataFile == "" {
		dataFile = "transactions.json"
	}

	store, err := NewStore(dataFile)
	if err != nil {
		log.Fatalf("cannot open money store: %v", err)
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      buildMux(store),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("oopswallet listening on port %s", port)
	log.Fatal(server.ListenAndServe())
}

// buildMux wires every route to the store. Tests use this same
// function, so the tests run the real server routes.
func buildMux(store *Store) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/wallets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, store.Wallets())
	})
	mux.HandleFunc("/summary", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		month := strings.TrimSpace(r.URL.Query().Get("month"))
		if month != "" {
			if _, err := time.Parse("2006-01", month); err != nil {
				writeError(w, http.StatusBadRequest, "month must look like 2026-12")
				return
			}
		}
		writeJSON(w, http.StatusOK, store.Summary(month))
	})
	mux.HandleFunc("/budgets", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, store.Budgets())
		case http.MethodPost:
			var budget Budget
			if err := json.NewDecoder(r.Body).Decode(&budget); err != nil {
				writeError(w, http.StatusBadRequest, "bad json")
				return
			}
			saved, err := store.SetBudget(budget)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, saved)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/budgets/", func(w http.ResponseWriter, r *http.Request) {
		category := strings.TrimPrefix(r.URL.Path, "/budgets/")
		if category == "" || strings.Contains(category, "/") {
			writeError(w, http.StatusBadRequest, "bad budget category")
			return
		}
		switch r.Method {
		case http.MethodPut:
			var budget Budget
			if err := json.NewDecoder(r.Body).Decode(&budget); err != nil {
				writeError(w, http.StatusBadRequest, "bad json")
				return
			}
			budget.Category = category
			saved, err := store.SetBudget(budget)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, saved)
		case http.MethodDelete:
			deleted, err := store.DeleteBudget(category)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not delete budget")
				return
			}
			if !deleted {
				writeError(w, http.StatusNotFound, "budget not found")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/transactions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query()
			writeJSON(w, http.StatusOK, store.Search(q.Get("q"), q.Get("type"), q.Get("category"), q.Get("wallet"), q.Get("month")))
		case http.MethodPost:
			createTransactionHandler(store, w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/transactions/", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(strings.TrimPrefix(r.URL.Path, "/transactions/"), w)
		if !ok {
			return
		}
		switch r.Method {
		case http.MethodGet:
			tx, found := store.Get(id)
			if !found {
				writeError(w, http.StatusNotFound, "transaction not found")
				return
			}
			writeJSON(w, http.StatusOK, tx)
		case http.MethodPut:
			var tx Transaction
			if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
				writeError(w, http.StatusBadRequest, "bad json")
				return
			}
			updated, found, err := store.Update(id, tx)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			if !found {
				writeError(w, http.StatusNotFound, "transaction not found")
				return
			}
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			deleted, err := store.Delete(id)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not delete transaction")
				return
			}
			if !deleted {
				writeError(w, http.StatusNotFound, "transaction not found")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})

	return mux
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// parseID takes the id out of a path like /transactions/3. It
// writes a 400 itself and returns false when the id is bad.
func parseID(text string, w http.ResponseWriter) (int, bool) {
	if text == "" || strings.Contains(text, "/") {
		writeError(w, http.StatusBadRequest, "bad transaction id")
		return 0, false
	}
	id, err := strconv.Atoi(text)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad transaction id")
		return 0, false
	}
	return id, true
}

func createTransactionHandler(store *Store, w http.ResponseWriter, r *http.Request) {
	var tx Transaction
	if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	created, err := store.Create(tx)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
