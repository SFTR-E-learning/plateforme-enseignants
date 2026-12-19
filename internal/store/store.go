// Package store implements a small JSON snapshot persistence layer with file
// locking, behind a Repository interface. It is the single choke point for all
// data access: replacing it with Postgres means implementing the same
// Repository interface over *sql/pgx and swapping the constructor in main,
// with no handler code changes.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Repository is the persistence contract. The JSON Store implements it; a
// future Postgres store will implement the same methods.
type Repository interface {
	Save() error
	GetUser(id string) *User
	GetUserByEmail(email string) *User
	PutUser(u *User)
	ListUsers() []*User
	GetPlan(id string) *Plan
	PutPlan(p *Plan)
	DeletePlan(id string)
	ListPlans() []*Plan
	GetOrder(id string) *Order
	GetOrderByCheckoutID(cid string) *Order
	PutOrder(o *Order)
	ListOrders() []*Order
	GetReview(id string) *Review
	PutReview(r *Review)
	ListReviews() []*Review
	PutComment(c *Comment)
	ListComments() []*Comment
	PutPayout(p *Payout)
	GetPayout(id string) *Payout
	ListPayouts() []*Payout
	AddLedger(e *LedgerEntry)
	ListLedger() []*LedgerEntry
	PutQuizAttempt(a *QuizAttempt)
	ListQuizAttempts() []*QuizAttempt
	PutFileMeta(f *FileMeta)
	GetFileMeta(id string) *FileMeta
	ListFileMetas() []*FileMeta
	AddActivity(a *Activity)
	ListActivities() []*Activity
	UpdateOrder(orderID, ledgerID string, at time.Time) (*Order, *Plan, bool)
	AddPayoutAtomic(p *Payout) (int, bool)
}

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Phone        string    `json:"phone,omitempty"`
	Wilaya       string    `json:"wilaya,omitempty"`
	Bio          string    `json:"bio,omitempty"`
	PayoutInfo   string    `json:"payout_info,omitempty"`
	Role         string    `json:"role"`
	PassHash     string    `json:"pass_hash"`
	TOTPSecret   string    `json:"totp_secret,omitempty"`
	TOTPEnabled  bool      `json:"totp_enabled"`
	TOTPLastStep int64     `json:"totp_last_step,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type Material struct {
	FileID string `json:"file_id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Ext    string `json:"ext"`
}

type QuizQuestion struct {
	ID      string   `json:"id"`
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices"`
	Answer  int      `json:"answer"`
}

type Quiz struct {
	Title     string         `json:"title"`
	Questions []QuizQuestion `json:"questions"`
}

type Plan struct {
	ID          string     `json:"id"`
	AuthorID    string     `json:"author_id"`
	Title       string     `json:"title"`
	Subject     string     `json:"subject"`
	Level       string     `json:"level"`
	Year        string     `json:"year"`
	Topic       string     `json:"topic"`
	Objective   string     `json:"objective"`
	Tags        []string   `json:"tags"`
	Price       int        `json:"price"`
	FreePreview string     `json:"free_preview"`
	Content     string     `json:"content"`
	Materials   []Material `json:"materials"`
	Quiz        *Quiz      `json:"quiz,omitempty"`
	Status      string     `json:"status"`
	RatingSum   int        `json:"rating_sum"`
	RatingCount int        `json:"rating_count"`
	SalesCount  int        `json:"sales_count"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Order struct {
	ID          string    `json:"id"`
	BuyerID     string    `json:"buyer_id"`
	PlanID      string    `json:"plan_id"`
	Amount      int       `json:"amount"`
	Commission  int       `json:"commission"`
	AuthorShare int       `json:"author_share"`
	Method      string    `json:"method"`
	Status      string    `json:"status"`
	ConfirmCode string    `json:"confirm_code,omitempty"`
	CheckoutID  string    `json:"checkout_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	PaidAt      time.Time `json:"paid_at,omitempty"`
}

type Review struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"plan_id"`
	UserID    string    `json:"user_id"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

type Comment struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"plan_id"`
	UserID    string    `json:"user_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type Payout struct {
	ID        string    `json:"id"`
	MasterID  string    `json:"master_id"`
	Amount    int       `json:"amount"`
	Status    string    `json:"status"`
	BankInfo  string    `json:"bank_info,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	PaidAt    time.Time `json:"paid_at,omitempty"`
}

type LedgerEntry struct {
	ID        string    `json:"id"`
	MasterID  string    `json:"master_id"`
	OrderID   string    `json:"order_id"`
	PlanID    string    `json:"plan_id"`
	Amount    int       `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

type QuizAttempt struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"plan_id"`
	UserID    string    `json:"user_id"`
	Score     int       `json:"score"`
	Total     int       `json:"total"`
	CreatedAt time.Time `json:"created_at"`
}

type FileMeta struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"owner_id"`
	OrigName  string    `json:"orig_name"`
	Stored    string    `json:"stored"`
	Ext       string    `json:"ext"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

type Activity struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type snapshot struct {
	Users        []*User        `json:"users"`
	Plans        []*Plan        `json:"plans"`
	Orders       []*Order       `json:"orders"`
	Reviews      []*Review      `json:"reviews"`
	Comments     []*Comment     `json:"comments"`
	Payouts      []*Payout      `json:"payouts"`
	Ledger       []*LedgerEntry `json:"ledger"`
	QuizAttempts []*QuizAttempt `json:"quiz_attempts"`
	FileMetas    []*FileMeta    `json:"file_metas"`
	Activities   []*Activity    `json:"activities"`
}

// Store is the JSON snapshot implementation of Repository.
type Store struct {
	mu    sync.Mutex
	path  string
	flock *os.File
	data  *snapshot
}

var _ Repository = (*Store)(nil)

// Open loads (or creates) the snapshot file and takes an advisory flock so
// several processes on the same data dir cannot write concurrently.
func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// MkdirAll leaves an existing directory untouched; tighten it so the
	// snapshot (password hashes, TOTP secrets, payout details) stays private.
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	s := &Store{path: path, flock: lock, data: &snapshot{}}
	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, s.data); err != nil {
			return nil, err
		}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// Save writes the snapshot atomically under the exclusive file lock.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) GetUser(id string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.data.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (s *Store) GetUserByEmail(email string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := strings.ToLower(strings.TrimSpace(email))
	for _, u := range s.data.Users {
		if strings.ToLower(u.Email) == e {
			return u
		}
	}
	return nil
}

func (s *Store) PutUser(u *User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.Users {
		if x.ID == u.ID {
			s.data.Users[i] = u
			return
		}
	}
	s.data.Users = append(s.data.Users, u)
}

func (s *Store) ListUsers() []*User {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*User, len(s.data.Users))
	copy(out, s.data.Users)
	return out
}

func (s *Store) GetPlan(id string) *Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.data.Plans {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) PutPlan(p *Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.Plans {
		if x.ID == p.ID {
			s.data.Plans[i] = p
			return
		}
	}
	s.data.Plans = append(s.data.Plans, p)
}

func (s *Store) DeletePlan(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Plans[:0]
	for _, p := range s.data.Plans {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.data.Plans = out
}

func (s *Store) ListPlans() []*Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Plan, len(s.data.Plans))
	copy(out, s.data.Plans)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// UpdateOrder performs the whole paid transition of an order in one critical
// section: it refuses an order that is missing or already paid, marks it paid,
// increments the plan sales counter and credits the author ledger entry. A
// concurrent Chargily retry or a double click gets ok=false and credits nothing.
func (s *Store) UpdateOrder(orderID, ledgerID string, at time.Time) (*Order, *Plan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o *Order
	for _, x := range s.data.Orders {
		if x.ID == orderID {
			o = x
			break
		}
	}
	if o == nil || o.Status == "paid" {
		return nil, nil, false
	}
	var p *Plan
	for _, x := range s.data.Plans {
		if x.ID == o.PlanID {
			p = x
			break
		}
	}
	if p == nil {
		return nil, nil, false
	}
	o.Status = "paid"
	o.PaidAt = at
	p.SalesCount++
	s.data.Ledger = append(s.data.Ledger, &LedgerEntry{
		ID: ledgerID, MasterID: p.AuthorID, OrderID: o.ID,
		PlanID: p.ID, Amount: o.AuthorShare, CreatedAt: at,
	})
	return o, p, true
}

// AddPayoutAtomic checks the master's available balance and appends the payout
// request under one lock, so two concurrent requests cannot both pass the
// balance check and over-pay the same earnings.
func (s *Store) AddPayoutAtomic(p *Payout) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	earned, reserved := 0, 0
	for _, e := range s.data.Ledger {
		if e.MasterID == p.MasterID {
			earned += e.Amount
		}
	}
	for _, x := range s.data.Payouts {
		if x.MasterID != p.MasterID {
			continue
		}
		if x.Status == "requested" || x.Status == "paid" {
			reserved += x.Amount
		}
	}
	available := earned - reserved
	if p.Amount > available {
		return available, false
	}
	s.data.Payouts = append(s.data.Payouts, p)
	return available, true
}

func (s *Store) GetOrder(id string) *Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.data.Orders {
		if o.ID == id {
			return o
		}
	}
	return nil
}

func (s *Store) GetOrderByCheckoutID(cid string) *Order {
	if cid == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.data.Orders {
		if o.CheckoutID == cid {
			return o
		}
	}
	return nil
}

func (s *Store) PutOrder(o *Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.Orders {
		if x.ID == o.ID {
			s.data.Orders[i] = x.mergeFrom(o)
			return
		}
	}
	s.data.Orders = append(s.data.Orders, o)
}

func (o *Order) mergeFrom(src *Order) *Order { return src }

func (s *Store) ListOrders() []*Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Order, len(s.data.Orders))
	copy(out, s.data.Orders)
	return out
}

func (s *Store) GetReview(id string) *Review {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.data.Reviews {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (s *Store) PutReview(r *Review) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.Reviews {
		if x.ID == r.ID {
			s.data.Reviews[i] = r
			return
		}
	}
	s.data.Reviews = append(s.data.Reviews, r)
}

func (s *Store) ListReviews() []*Review {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Review, len(s.data.Reviews))
	copy(out, s.data.Reviews)
	return out
}

func (s *Store) PutComment(c *Comment) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Comments = append(s.data.Comments, c)
}

func (s *Store) ListComments() []*Comment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Comment, len(s.data.Comments))
	copy(out, s.data.Comments)
	return out
}

func (s *Store) PutPayout(p *Payout) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.Payouts {
		if x.ID == p.ID {
			s.data.Payouts[i] = p
			return
		}
	}
	s.data.Payouts = append(s.data.Payouts, p)
}

func (s *Store) GetPayout(id string) *Payout {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.data.Payouts {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) ListPayouts() []*Payout {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Payout, len(s.data.Payouts))
	copy(out, s.data.Payouts)
	return out
}

func (s *Store) AddLedger(e *LedgerEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Ledger = append(s.data.Ledger, e)
}

func (s *Store) ListLedger() []*LedgerEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*LedgerEntry, len(s.data.Ledger))
	copy(out, s.data.Ledger)
	return out
}

func (s *Store) PutQuizAttempt(a *QuizAttempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.QuizAttempts = append(s.data.QuizAttempts, a)
}

func (s *Store) ListQuizAttempts() []*QuizAttempt {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*QuizAttempt, len(s.data.QuizAttempts))
	copy(out, s.data.QuizAttempts)
	return out
}

func (s *Store) PutFileMeta(f *FileMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.data.FileMetas {
		if x.ID == f.ID {
			s.data.FileMetas[i] = f
			return
		}
	}
	s.data.FileMetas = append(s.data.FileMetas, f)
}

func (s *Store) GetFileMeta(id string) *FileMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.data.FileMetas {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Store) ListFileMetas() []*FileMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*FileMeta, len(s.data.FileMetas))
	copy(out, s.data.FileMetas)
	return out
}

func (s *Store) AddActivity(a *Activity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Activities) > 5000 {
		s.data.Activities = s.data.Activities[1000:]
	}
	s.data.Activities = append(s.data.Activities, a)
}

func (s *Store) ListActivities() []*Activity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Activity, len(s.data.Activities))
	copy(out, s.data.Activities)
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
