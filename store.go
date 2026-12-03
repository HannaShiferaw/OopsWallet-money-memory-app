package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Transaction is one bit of money in or out: a salary, rent, food,
// anything you want to remember so it does not slip away.
type Transaction struct {
	ID       int     `json:"id"`
	Type     string  `json:"type"` // "income" or "expense"
	Amount   float64 `json:"amount"`
	Category string  `json:"category"`
	Wallet   string  `json:"wallet"`
	Date     string  `json:"date"` // YYYY-MM-DD
	Note     string  `json:"note"`
}

// Budget is a monthly spending limit for one category, like Food.
type Budget struct {
	Category     string  `json:"category"`
	MonthlyLimit float64 `json:"monthly_limit"`
}

// Wallet is a place money lives, like Bank or Cash. Its balance is
// worked out from the transactions, not stored on its own.
type Wallet struct {
	Name    string  `json:"name"`
	Balance float64 `json:"balance"`
}

// CategorySpend is what was spent in one category in a month, next
// to its budget limit, and whether it went over.
type CategorySpend struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Budget   float64 `json:"budget"`
	Over     bool    `json:"over_budget"`
}

// Summary is the month in one picture: money in, money out, what
// is left, and how each category did against its budget.
type Summary struct {
	Month            string          `json:"month"`
	TotalIncome      float64         `json:"total_income"`
	TotalExpense     float64         `json:"total_expense"`
	Balance          float64         `json:"balance"`
	ByCategory       []CategorySpend `json:"by_category"`
	ByWallet         []Wallet        `json:"by_wallet"`
	TransactionCount int             `json:"transaction_count"`
}

// savedData is what lives in transactions.json on disk.
type savedData struct {
	Transactions []Transaction `json:"transactions"`
	Budgets      []Budget      `json:"budgets"`
	NextID       int           `json:"next_id"`
}

// Store keeps the transactions and budgets in memory and saves them
// to a JSON file so they are still there after a restart. A plain
// file is enough for a small project like this: it needs no
// database server and no password in the code.
type Store struct {
	mu           sync.Mutex
	path         string
	transactions []Transaction
	budgets      []Budget
	nextID       int
}

// NewStore loads transactions from path, or seeds a few when the
// file does not exist yet.
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.transactions = seedTransactions()
			s.budgets = seedBudgets()
			s.nextID = len(s.transactions) + 1
			return s, s.saveLocked()
		}
		return nil, fmt.Errorf("read store file: %w", err)
	}
	if len(data) == 0 {
		s.transactions = seedTransactions()
		s.budgets = seedBudgets()
		s.nextID = len(s.transactions) + 1
		return s, s.saveLocked()
	}

	var saved savedData
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parse store file: %w", err)
	}
	s.transactions = saved.Transactions
	s.budgets = saved.Budgets
	s.nextID = saved.NextID
	if s.nextID <= 0 {
		s.nextID = 1
		for _, t := range s.transactions {
			if t.ID >= s.nextID {
				s.nextID = t.ID + 1
			}
		}
	}
	if s.transactions == nil {
		s.transactions = []Transaction{}
	}
	if s.budgets == nil {
		s.budgets = []Budget{}
	}
	return s, nil
}

func seedTransactions() []Transaction {
	return []Transaction{
		{ID: 1, Type: "income", Amount: 45000, Category: "Salary", Wallet: "Bank", Date: "2026-12-01", Note: "monthly salary"},
		{ID: 2, Type: "expense", Amount: 12000, Category: "Rent", Wallet: "Bank", Date: "2026-12-01", Note: "house rent"},
		{ID: 3, Type: "expense", Amount: 4500, Category: "Food", Wallet: "Cash", Date: "2026-12-02", Note: "weekly shopping"},
		{ID: 4, Type: "expense", Amount: 1500, Category: "Transport", Wallet: "Cash", Date: "2026-12-02", Note: "bus and taxi"},
		{ID: 5, Type: "expense", Amount: 800, Category: "Food", Wallet: "Cash", Date: "2026-12-03", Note: "coffee with a friend"},
	}
}

func seedBudgets() []Budget {
	return []Budget{
		{Category: "Food", MonthlyLimit: 6000},
		{Category: "Transport", MonthlyLimit: 2000},
		{Category: "Rent", MonthlyLimit: 12000},
	}
}

// saveLocked writes the current data to disk through a temporary
// file, so a crash mid-write cannot leave a half-written file.
// Callers must hold s.mu.
func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(savedData{
		Transactions: s.transactions, Budgets: s.budgets, NextID: s.nextID,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode transactions: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write store file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

func validateTransaction(t Transaction) error {
	if t.Type != "income" && t.Type != "expense" {
		return fmt.Errorf("type must be income or expense")
	}
	if t.Amount <= 0 {
		return fmt.Errorf("amount must be more than zero")
	}
	if strings.TrimSpace(t.Category) == "" {
		return fmt.Errorf("category is required")
	}
	if strings.TrimSpace(t.Wallet) == "" {
		return fmt.Errorf("wallet is required")
	}
	if t.Date != "" {
		if _, err := time.Parse("2006-01-02", t.Date); err != nil {
			return fmt.Errorf("date must look like 2026-12-03")
		}
	}
	return nil
}

// List returns every transaction, newest first.
func (s *Store) List() []Transaction {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Transaction, len(s.transactions))
	copy(out, s.transactions)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID > out[j].ID
		}
		return out[i].Date > out[j].Date
	})
	return out
}

// Search returns transactions matching the filters. Empty filters
// match everything. q looks in category, wallet and note.
func (s *Store) Search(q, typ, category, wallet, month string) []Transaction {
	s.mu.Lock()
	defer s.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	var out []Transaction
	for _, t := range s.transactions {
		if q != "" && !strings.Contains(strings.ToLower(t.Category+" "+t.Wallet+" "+t.Note), q) {
			continue
		}
		if typ != "" && t.Type != typ {
			continue
		}
		if category != "" && !strings.EqualFold(t.Category, category) {
			continue
		}
		if wallet != "" && !strings.EqualFold(t.Wallet, wallet) {
			continue
		}
		if month != "" && !strings.HasPrefix(t.Date, month) {
			continue
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID > out[j].ID
		}
		return out[i].Date > out[j].Date
	})
	return out
}

func (s *Store) Get(id int) (Transaction, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.transactions {
		if t.ID == id {
			return t, true
		}
	}
	return Transaction{}, false
}

func (s *Store) Create(t Transaction) (Transaction, error) {
	if t.Date == "" {
		t.Date = time.Now().Format("2006-01-02")
	}
	if err := validateTransaction(t); err != nil {
		return Transaction{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.ID = s.nextID
	s.nextID++
	s.transactions = append(s.transactions, t)
	if err := s.saveLocked(); err != nil {
		return Transaction{}, err
	}
	return t, nil
}

func (s *Store) Update(id int, t Transaction) (Transaction, bool, error) {
	if t.Date == "" {
		t.Date = time.Now().Format("2006-01-02")
	}
	if err := validateTransaction(t); err != nil {
		return Transaction{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.transactions {
		if old.ID == id {
			t.ID = id
			s.transactions[i] = t
			if err := s.saveLocked(); err != nil {
				return Transaction{}, true, err
			}
			return t, true, nil
		}
	}
	return Transaction{}, false, nil
}

func (s *Store) Delete(id int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.transactions {
		if t.ID == id {
			s.transactions = append(s.transactions[:i], s.transactions[i+1:]...)
			if err := s.saveLocked(); err != nil {
				return true, err
			}
			return true, nil
		}
	}
	return false, nil
}

// Wallets works out each wallet's balance from the transactions:
// income adds, expense takes away.
func (s *Store) Wallets() []Wallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	balances := map[string]float64{}
	for _, t := range s.transactions {
		if t.Type == "income" {
			balances[t.Wallet] += t.Amount
		} else {
			balances[t.Wallet] -= t.Amount
		}
	}
	names := make([]string, 0, len(balances))
	for name := range balances {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]Wallet, 0, len(names))
	for _, name := range names {
		out = append(out, Wallet{Name: name, Balance: balances[name]})
	}
	return out
}

// Budgets returns every budget, sorted by category.
func (s *Store) Budgets() []Budget {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Budget, len(s.budgets))
	copy(out, s.budgets)
	sort.Slice(out, func(i, j int) bool { return out[i].Category < out[j].Category })
	return out
}

func (s *Store) SetBudget(b Budget) (Budget, error) {
	b.Category = strings.TrimSpace(b.Category)
	if b.Category == "" {
		return Budget{}, fmt.Errorf("category is required")
	}
	if b.MonthlyLimit <= 0 {
		return Budget{}, fmt.Errorf("monthly limit must be more than zero")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.budgets {
		if strings.EqualFold(old.Category, b.Category) {
			s.budgets[i].MonthlyLimit = b.MonthlyLimit
			if err := s.saveLocked(); err != nil {
				return Budget{}, err
			}
			return s.budgets[i], nil
		}
	}
	s.budgets = append(s.budgets, b)
	if err := s.saveLocked(); err != nil {
		return Budget{}, err
	}
	return b, nil
}

func (s *Store) DeleteBudget(category string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, b := range s.budgets {
		if strings.EqualFold(b.Category, category) {
			s.budgets = append(s.budgets[:i], s.budgets[i+1:]...)
			if err := s.saveLocked(); err != nil {
				return true, err
			}
			return true, nil
		}
	}
	return false, nil
}

// Summary adds up one month: money in, money out, what is left,
// and how each category did against its budget.
func (s *Store) Summary(month string) Summary {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	summary := Summary{Month: month, ByCategory: []CategorySpend{}, ByWallet: []Wallet{}}
	spent := map[string]float64{}
	wallets := map[string]float64{}
	for _, t := range s.transactions {
		if !strings.HasPrefix(t.Date, month) {
			continue
		}
		summary.TransactionCount++
		if t.Type == "income" {
			summary.TotalIncome += t.Amount
			wallets[t.Wallet] += t.Amount
		} else {
			summary.TotalExpense += t.Amount
			spent[t.Category] += t.Amount
			wallets[t.Wallet] -= t.Amount
		}
	}
	summary.Balance = summary.TotalIncome - summary.TotalExpense

	budgetByCategory := map[string]float64{}
	for _, b := range s.budgets {
		budgetByCategory[strings.ToLower(b.Category)] = b.MonthlyLimit
	}
	categories := make([]string, 0, len(spent))
	for name := range spent {
		categories = append(categories, name)
	}
	sort.Strings(categories)
	for _, name := range categories {
		limit := budgetByCategory[strings.ToLower(name)]
		summary.ByCategory = append(summary.ByCategory, CategorySpend{
			Category: name, Spent: spent[name], Budget: limit, Over: limit > 0 && spent[name] > limit,
		})
	}
	walletNames := make([]string, 0, len(wallets))
	for name := range wallets {
		walletNames = append(walletNames, name)
	}
	sort.Strings(walletNames)
	for _, name := range walletNames {
		summary.ByWallet = append(summary.ByWallet, Wallet{Name: name, Balance: wallets[name]})
	}
	return summary
}
