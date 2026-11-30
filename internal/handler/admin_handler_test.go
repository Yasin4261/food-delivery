package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/Yasin4261/food-delivery/internal/domain"
)

// fakeAdminRepo implements domain.AdminRepository over the shared in-memory
// fakes, so admin mutations really affect login/browse in the same test.
type fakeAdminRepo struct {
	users   *fakeUserRepo
	chefs   *fakeChefRepo
	orders  *fakeOrderRepo
	items   *fakeMenuItemRepo
	reviews *fakeReviewRepo
	promos  *fakePromoRepo // shared with the order service, so admin-created promos are orderable
	audits  []*domain.AuditEntry
}

func newFakeAdminRepo(u *fakeUserRepo, c *fakeChefRepo, o *fakeOrderRepo, i *fakeMenuItemRepo, rv *fakeReviewRepo, p *fakePromoRepo) *fakeAdminRepo {
	return &fakeAdminRepo{users: u, chefs: c, orders: o, items: i, reviews: rv, promos: p}
}

// record appends an audit entry (with before/after) exactly as the real adapter
// would inside the mutation's transaction.
func (f *fakeAdminRepo) record(e *domain.AuditEntry, before, after any) {
	if before != nil {
		e.Before = auditJSONTest(before)
	}
	if after != nil {
		e.After = auditJSONTest(after)
	}
	cp := *e
	f.audits = append(f.audits, &cp)
}

// UserDetail / OrderDetail / ChefDetail compose the same support context the
// Postgres adapter does (#119).
func (f *fakeAdminRepo) UserDetail(ctx context.Context, userID int) (*domain.AdminUserDetail, error) {
	user, err := f.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &domain.AdminUserDetail{User: user, Orders: []*domain.Order{}, Reviews: []*domain.Review{}}
	if chef, err := f.chefs.FindByUserID(ctx, userID); err == nil {
		out.Chef = chef
	}
	if orders, _, err := f.orders.ListByUser(ctx, userID, domain.AdminDetailLimit, 0); err == nil && orders != nil {
		out.Orders = orders
	}
	if reviews, err := f.reviews.ListByUser(ctx, userID); err == nil && reviews != nil {
		out.Reviews = reviews
	}
	return out, nil
}

func (f *fakeAdminRepo) OrderDetail(ctx context.Context, orderID int) (*domain.AdminOrderDetail, error) {
	order, err := f.orders.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	out := &domain.AdminOrderDetail{Order: order, Payments: []*domain.PaymentSession{}}
	if customer, err := f.users.FindByID(ctx, order.UserID); err == nil {
		out.Customer = customer
	}
	return out, nil
}

func (f *fakeAdminRepo) ChefDetail(ctx context.Context, chefID int) (*domain.AdminChefDetail, error) {
	chef, ok := f.chefs.chefs[chefID]
	if !ok {
		return nil, domain.ErrChefNotFound
	}
	cp := *chef
	out := &domain.AdminChefDetail{Chef: &cp, Items: []*domain.MenuItem{}, Orders: []*domain.Order{}}
	if owner, err := f.users.FindByID(ctx, chef.UserID); err == nil {
		out.Owner = owner
	}
	if items, _, err := f.items.ListByChef(ctx, chefID, domain.AdminDetailLimit, 0); err == nil && items != nil {
		out.Items = items
	}
	if orders, _, err := f.orders.ListByChef(ctx, chefID, domain.AdminDetailLimit, 0); err == nil && orders != nil {
		out.Orders = orders
	}
	return out, nil
}

// auditJSONTest marshals a before/after snapshot like the real adapter.
func auditJSONTest(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// matchesQuery mirrors the adapter's case-insensitive substring match.
func matchesQuery(q string, fields ...string) bool {
	if q == "" {
		return true
	}
	q = strings.ToLower(q)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func (f *fakeAdminRepo) ListUsers(_ context.Context, filters domain.AdminUserFilters, limit, offset int) ([]*domain.User, int, error) {
	all := make([]*domain.User, 0, len(f.users.users))
	for _, u := range f.users.users {
		if !matchesQuery(filters.Query, u.Email, u.Username) {
			continue
		}
		if filters.Role != "" && u.Role != filters.Role {
			continue
		}
		if filters.Active != nil && u.IsActive != *filters.Active {
			continue
		}
		cp := *u
		all = append(all, &cp)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	// total is the count of MATCHING rows, not the table size — the page
	// envelope must agree with the filter.
	total := len(all)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (f *fakeAdminRepo) SetUserActive(_ context.Context, e *domain.AuditEntry, userID int, active bool) error {
	u, ok := f.users.users[userID]
	if !ok {
		return domain.ErrUserNotFound
	}
	before := u.IsActive
	u.IsActive = active
	f.record(e, map[string]bool{"is_active": before}, map[string]bool{"is_active": active})
	return nil
}

func (f *fakeAdminRepo) ListChefs(_ context.Context, filters domain.AdminChefFilters, limit, offset int) ([]*domain.Chef, int, error) {
	all := make([]*domain.Chef, 0, len(f.chefs.chefs))
	for _, c := range f.chefs.chefs {
		if !matchesQuery(filters.Query, c.BusinessName) {
			continue
		}
		if filters.Active != nil && c.IsActive != *filters.Active {
			continue
		}
		cp := *c
		all = append(all, &cp)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, len(all), nil
}

func (f *fakeAdminRepo) SetChefActive(_ context.Context, e *domain.AuditEntry, chefID int, active bool) error {
	c, ok := f.chefs.chefs[chefID]
	if !ok {
		return domain.ErrChefNotFound
	}
	before := c.IsActive
	c.IsActive = active
	f.record(e, map[string]bool{"is_active": before}, map[string]bool{"is_active": active})
	return nil
}
func (f *fakeAdminRepo) UpdateUserProfile(_ context.Context, e *domain.AuditEntry, userID int, in domain.AdminUserProfileInput) (*domain.User, error) {
	u, ok := f.users.users[userID]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	before := map[string]any{"city": u.City}
	u.PhoneNumber, u.Address, u.City, u.State, u.ZipCode = in.PhoneNumber, in.Address, in.City, in.State, in.ZipCode
	u.Latitude, u.Longitude, u.EmailNotifications = in.Latitude, in.Longitude, in.EmailNotifications
	f.record(e, before, map[string]any{"city": in.City})
	cp := *u
	return &cp, nil
}
func (f *fakeAdminRepo) UpdateChefProfile(_ context.Context, e *domain.AuditEntry, chefID int, in domain.AdminChefProfileInput) (*domain.Chef, error) {
	c, ok := f.chefs.chefs[chefID]
	if !ok {
		return nil, domain.ErrChefNotFound
	}
	before := map[string]any{"business_name": c.BusinessName}
	c.BusinessName, c.Bio, c.Specialty = in.BusinessName, in.Bio, in.Specialty
	c.KitchenAddress, c.KitchenCity = in.KitchenAddress, in.KitchenCity
	c.KitchenLatitude, c.KitchenLongitude, c.DeliveryRadius = in.KitchenLatitude, in.KitchenLongitude, in.DeliveryRadius
	f.record(e, before, map[string]any{"business_name": in.BusinessName})
	cp := *c
	return &cp, nil
}
func (f *fakeAdminRepo) SetChefOnline(_ context.Context, e *domain.AuditEntry, chefID int, online bool) error {
	c, ok := f.chefs.chefs[chefID]
	if !ok {
		return domain.ErrChefNotFound
	}
	before := c.IsOnline
	c.IsOnline = online
	f.record(e, map[string]bool{"is_online": before}, map[string]bool{"is_online": online})
	return nil
}
func (f *fakeAdminRepo) SetChefAcceptingOrders(_ context.Context, e *domain.AuditEntry, chefID int, accepting bool) error {
	c, ok := f.chefs.chefs[chefID]
	if !ok {
		return domain.ErrChefNotFound
	}
	before := c.IsAcceptingOrders
	c.IsAcceptingOrders = accepting
	f.record(e, map[string]bool{"is_accepting_orders": before}, map[string]bool{"is_accepting_orders": accepting})
	return nil
}

// --- promo management (delegates storage to the shared promo fake) ---
func (f *fakeAdminRepo) ListPromos(ctx context.Context, limit, offset int) ([]*domain.PromoCode, int, error) {
	return f.promos.List(ctx, limit, offset)
}
func (f *fakeAdminRepo) FindPromo(_ context.Context, id int) (*domain.PromoCode, error) {
	if p, ok := f.promos.byID[id]; ok {
		cp := *p
		return &cp, nil
	}
	return nil, domain.ErrPromoNotFound
}
func (f *fakeAdminRepo) CreatePromo(ctx context.Context, e *domain.AuditEntry, p *domain.PromoCode) error {
	if err := f.promos.Create(ctx, p); err != nil {
		return err
	}
	e.TargetID = p.ID
	f.record(e, nil, map[string]any{"code": p.Code})
	return nil
}
func (f *fakeAdminRepo) UpdatePromo(_ context.Context, e *domain.AuditEntry, p *domain.PromoCode) error {
	existing, ok := f.promos.byID[p.ID]
	if !ok {
		return domain.ErrPromoNotFound
	}
	before := map[string]any{"code": existing.Code, "discount_value": existing.DiscountValue}
	delete(f.promos.byCode, existing.Code)
	cp := *p
	f.promos.byID[p.ID] = &cp
	f.promos.byCode[p.Code] = &cp
	f.record(e, before, map[string]any{"code": p.Code, "discount_value": p.DiscountValue})
	return nil
}
func (f *fakeAdminRepo) DeletePromo(_ context.Context, e *domain.AuditEntry, id int) error {
	existing, ok := f.promos.byID[id]
	if !ok {
		return domain.ErrPromoNotFound
	}
	delete(f.promos.byID, id)
	delete(f.promos.byCode, existing.Code)
	f.record(e, map[string]any{"code": existing.Code}, nil)
	return nil
}
func (f *fakeAdminRepo) SetPromoActive(ctx context.Context, e *domain.AuditEntry, id int, active bool) error {
	p, ok := f.promos.byID[id]
	if !ok {
		return domain.ErrPromoNotFound
	}
	before := p.IsActive
	if err := f.promos.SetActive(ctx, id, active); err != nil {
		return err
	}
	f.record(e, map[string]bool{"is_active": before}, map[string]bool{"is_active": active})
	return nil
}

// ListAudit returns recorded audit entries matching f, newest first. Order
// operations record onto the shared order fake (mirroring the single
// admin_audit_log table in production), so they are merged in here.
func (f *fakeAdminRepo) ListAudit(_ context.Context, filters domain.AuditFilters, limit, offset int) ([]*domain.AuditEntry, int, error) {
	all := append(append([]*domain.AuditEntry{}, f.audits...), f.orders.audits...)
	var matched []*domain.AuditEntry
	for i := len(all) - 1; i >= 0; i-- {
		e := all[i]
		if filters.Action != "" && e.Action != filters.Action {
			continue
		}
		if filters.TargetType != "" && e.TargetType != filters.TargetType {
			continue
		}
		if filters.TargetID != 0 && e.TargetID != filters.TargetID {
			continue
		}
		if filters.ActorID != 0 && e.ActorUserID != filters.ActorID {
			continue
		}
		cp := *e
		matched = append(matched, &cp)
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

func (f *fakeAdminRepo) ListOrders(_ context.Context, filters domain.AdminOrderFilters, limit, offset int) ([]*domain.Order, int, error) {
	all := make([]*domain.Order, 0, len(f.orders.orders))
	for _, o := range f.orders.orders {
		if filters.Status != "" && o.Status != filters.Status {
			continue
		}
		if filters.PaymentStatus != "" && o.PaymentStatus != filters.PaymentStatus {
			continue
		}
		if filters.UserID != 0 && o.UserID != filters.UserID {
			continue
		}
		all = append(all, cloneOrder(o, 0))
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID > all[j].ID })
	return all, len(all), nil
}

func (f *fakeAdminRepo) Stats(_ context.Context) (*domain.PlatformStats, error) {
	s := &domain.PlatformStats{TopChefs: []domain.TopChef{}}
	s.TotalUsers = len(f.users.users)
	s.TotalChefs = len(f.chefs.chefs)
	for _, c := range f.chefs.chefs {
		if c.IsActive {
			s.ActiveChefs++
		}
	}
	s.TotalOrders = len(f.orders.orders)
	return s, nil
}

// promoteAdmin flips a registered user to the admin role directly (admin is not
// self-assignable via the API — the first admin is seeded out of band).
func promoteAdmin(t *testing.T, users *fakeUserRepo, email string) {
	t.Helper()
	for _, u := range users.users {
		if u.Email == email {
			u.Role = domain.RoleAdmin
			return
		}
	}
	t.Fatalf("user %s not found to promote", email)
}

func TestAdminHTTP_RoleGuard(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")
	chefToken, _ := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = users

	for _, path := range []string{"/api/v2/admin/stats", "/api/v2/admin/users", "/api/v2/admin/orders"} {
		if rec := do(t, srv, http.MethodGet, path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s anon = %d, want 401", path, rec.Code)
		}
		if rec := do(t, srv, http.MethodGet, path, customer, ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s customer = %d, want 403", path, rec.Code)
		}
		if rec := do(t, srv, http.MethodGet, path, chefToken, ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s chef = %d, want 403", path, rec.Code)
		}
	}
}

func TestAdminHTTP_ModerationAndStats(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	// A fresh token so the promoted role is in the claims.
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, _ := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	victim := registerCustomerToken(t, srv, "victim", "victim@example.com")
	_ = chefToken

	// Stats reachable for admin; no password hash in the user list.
	rec := do(t, srv, http.MethodGet, "/api/v2/admin/stats", admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stats = %d (%s)", rec.Code, rec.Body)
	}
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/users", admin, "")
	var page pageResp[map[string]any]
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if page.Total < 3 {
		t.Errorf("users total = %d, want >= 3", page.Total)
	}
	for _, u := range page.Data {
		if _, leaked := u["password_hash"]; leaked {
			t.Fatal("password_hash leaked in admin user list")
		}
	}

	// Deactivate the victim -> their login is blocked.
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/users/3/active", admin, `{"active":false,"reason":"policy violation"}`); rec.Code != http.StatusOK {
		t.Fatalf("deactivate = %d (%s)", rec.Code, rec.Body)
	}
	_ = victim
	if rec := do(t, srv, http.MethodPost, "/api/v2/auth/login", "",
		`{"email":"victim@example.com","password":"secret123"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("deactivated login = %d, want 401", rec.Code)
	}

	// Admin cannot deactivate their own account.
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/users/1/active", admin, `{"active":false}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("self-deactivate = %d, want 422", rec.Code)
	}

	// Unknown user -> 404.
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/users/9999/active", admin, `{"active":false,"reason":"cleanup"}`); rec.Code != http.StatusNotFound {
		t.Errorf("unknown user = %d, want 404", rec.Code)
	}
}

// A deactivated chef disappears from browse and can't receive orders.
func TestAdminHTTP_DeactivateChefHidesAndBlocks(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	cust := registerCustomerToken(t, srv, "cust", "cust@example.com")

	// Chef is visible on browse before deactivation.
	rec := do(t, srv, http.MethodGet, "/api/v2/chefs", "", "")
	if p := decodePage[domain.Chef](t, rec.Body.Bytes()); len(p.Data) != 1 {
		t.Fatalf("browse before = %d chefs, want 1", len(p.Data))
	}

	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/chefs/1/active", admin, `{"active":false,"reason":"hygiene complaint"}`); rec.Code != http.StatusOK {
		t.Fatalf("deactivate chef = %d (%s)", rec.Code, rec.Body)
	}

	// Hidden from browse.
	rec = do(t, srv, http.MethodGet, "/api/v2/chefs", "", "")
	if p := decodePage[domain.Chef](t, rec.Body.Bytes()); len(p.Data) != 0 {
		t.Errorf("browse after = %d chefs, want 0 (deactivated hidden)", len(p.Data))
	}

	// New order to the deactivated chef is rejected: their dishes are hidden
	// and the chef lookup (active-only) fails, so a stale cart can't order.
	body := `{"delivery_address":"x","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", cust, body); rec.Code != http.StatusNotFound {
		t.Errorf("order to deactivated chef = %d, want 404 (%s)", rec.Code, rec.Body)
	}
}

func TestAdminHTTP_PromoCodesAndCheckout(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	// Non-admin can't manage promos.
	cust := registerCustomerToken(t, srv, "cust", "cust@example.com")
	if rec := do(t, srv, http.MethodGet, "/api/v2/admin/promos", cust, ""); rec.Code != http.StatusForbidden {
		t.Errorf("customer list promos = %d, want 403", rec.Code)
	}

	// Create a 20% code.
	rec := do(t, srv, http.MethodPost, "/api/v2/admin/promos", admin,
		`{"code":"welcome20","discount_type":"percent","discount_value":20}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create promo = %d (%s)", rec.Code, rec.Body)
	}
	var promo map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &promo)
	if promo["code"] != "WELCOME20" {
		t.Errorf("code not normalised: %v", promo["code"])
	}

	// Invalid definition -> 400.
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/promos", admin,
		`{"code":"bad","discount_type":"half","discount_value":10}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad promo type = %d, want 400", rec.Code)
	}
	// Duplicate -> 409.
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/promos", admin,
		`{"code":"welcome20","discount_type":"fixed","discount_value":5}`); rec.Code != http.StatusConflict {
		t.Errorf("duplicate promo = %d, want 409", rec.Code)
	}

	// A customer applies it at checkout.
	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	body := `{"delivery_address":"x","payment_method":"cash","promo_code":"welcome20","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":2}]}`
	rec = do(t, srv, http.MethodPost, "/api/v2/orders", cust, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("order with promo = %d (%s)", rec.Code, rec.Body)
	}
	var order map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &order)
	if order["discount"] != float64(2) { // seedChefWithItem price 5 * 2 = 10, 20% = 2
		t.Errorf("discount = %v, want 2", order["discount"])
	}
	if order["promo_code"] != "WELCOME20" {
		t.Errorf("promo not snapshotted on order: %v", order["promo_code"])
	}

	// Deactivate it -> a new order can't use it (422).
	id := int(promo["id"].(float64))
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/promos/"+itoa(id)+"/active", admin, `{"active":false}`); rec.Code != http.StatusOK {
		t.Fatalf("deactivate promo = %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", cust, body); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("order with deactivated promo = %d, want 422", rec.Code)
	}
}

// Search/filter/pagination on the admin lists (#118): the support console must
// be able to find one person or one class of order, and the page envelope's
// total must reflect the FILTER, not the table size.
func TestAdminHTTP_ListFilters(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	cust := registerCustomerToken(t, srv, "alice", "alice@example.com")
	registerCustomerToken(t, srv, "bob", "bob@example.com")

	listUsers := func(qs string) pageResp[map[string]any] {
		t.Helper()
		rec := do(t, srv, http.MethodGet, "/api/v2/admin/users"+qs, admin, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET users%s = %d (%s)", qs, rec.Code, rec.Body)
		}
		return decodePage[map[string]any](t, rec.Body.Bytes())
	}

	// Free-text over email/username, case-insensitively.
	if p := listUsers("?q=alice"); p.Total != 1 || p.Data[0]["username"] != "alice" {
		t.Errorf("q=alice -> total=%d data=%v, want exactly alice", p.Total, p.Data)
	}
	if p := listUsers("?q=ALICE"); p.Total != 1 {
		t.Errorf("q=ALICE -> total=%d, want case-insensitive match", p.Total)
	}
	// Role filter.
	if p := listUsers("?role=chef"); p.Total != 1 || p.Data[0]["role"] != "chef" {
		t.Errorf("role=chef -> total=%d, want only the chef", p.Total)
	}
	// A filter that matches nothing yields an empty page, not everything.
	if p := listUsers("?q=nobody-here"); p.Total != 0 || len(p.Data) != 0 {
		t.Errorf("q=nobody-here -> total=%d len=%d, want 0/0", p.Total, len(p.Data))
	}
	// Unknown role is rejected rather than silently ignored.
	if rec := do(t, srv, http.MethodGet, "/api/v2/admin/users?role=wizard", admin, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("role=wizard = %d, want 400", rec.Code)
	}

	// active= is tri-state: absent means both.
	both := listUsers("").Total
	if p := listUsers("?active=true"); p.Total != both {
		t.Errorf("active=true total=%d, want %d (all seeded users are active)", p.Total, both)
	}
	if p := listUsers("?active=false"); p.Total != 0 {
		t.Errorf("active=false total=%d, want 0", p.Total)
	}

	// Pagination reports the full matching total, not the page size.
	p := listUsers("?limit=1")
	if len(p.Data) != 1 || p.Total != both {
		t.Errorf("limit=1 -> len=%d total=%d, want 1/%d", len(p.Data), p.Total, both)
	}

	// Orders: filter by status, payment status and customer.
	body := `{"delivery_address":"1 St","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", cust, body); rec.Code != http.StatusCreated {
		t.Fatalf("place order = %d (%s)", rec.Code, rec.Body)
	}
	listOrders := func(qs string) pageResp[map[string]any] {
		t.Helper()
		rec := do(t, srv, http.MethodGet, "/api/v2/admin/orders"+qs, admin, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET orders%s = %d (%s)", qs, rec.Code, rec.Body)
		}
		return decodePage[map[string]any](t, rec.Body.Bytes())
	}
	if p := listOrders("?status=pending"); p.Total != 1 {
		t.Errorf("status=pending total=%d, want 1", p.Total)
	}
	if p := listOrders("?status=delivered"); p.Total != 0 {
		t.Errorf("status=delivered total=%d, want 0", p.Total)
	}
	if p := listOrders("?payment_status=paid"); p.Total != 0 {
		t.Errorf("payment_status=paid total=%d, want 0 (cash order is pending)", p.Total)
	}
	if p := listOrders("?user_id=9999"); p.Total != 0 {
		t.Errorf("user_id=9999 total=%d, want 0", p.Total)
	}
	// Unknown lifecycle values are rejected.
	for _, qs := range []string{"?status=teleported", "?payment_status=maybe"} {
		if rec := do(t, srv, http.MethodGet, "/api/v2/admin/orders"+qs, admin, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("orders%s = %d, want 400", qs, rec.Code)
		}
	}

	// Chefs: free-text over the business name.
	rec := do(t, srv, http.MethodGet, "/api/v2/admin/chefs?q=zzz-no-such-kitchen", admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET chefs = %d", rec.Code)
	}
	if p := decodePage[map[string]any](t, rec.Body.Bytes()); p.Total != 0 {
		t.Errorf("chef q=zzz total=%d, want 0", p.Total)
	}

	// Filtering stays admin-only.
	if rec := do(t, srv, http.MethodGet, "/api/v2/admin/users?q=alice", cust, ""); rec.Code != http.StatusForbidden {
		t.Errorf("customer filtering users = %d, want 403", rec.Code)
	}
}

// Support drill-in (#119): admin opens one account / order / kitchen and gets
// the whole context in a single call — without leaking secrets.
func TestAdminHTTP_DetailViews(t *testing.T) {
	srv, chefs, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	cust := registerCustomerToken(t, srv, "cust", "cust@example.com")
	body := `{"delivery_address":"1 St","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	rec := do(t, srv, http.MethodPost, "/api/v2/orders", cust, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("place order = %d (%s)", rec.Code, rec.Body)
	}
	var placed domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &placed)

	// --- user detail: the customer, with the order they placed -------------
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/users/3", admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("user detail = %d (%s)", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "password_hash") {
		t.Fatal("user detail leaked password_hash")
	}
	var ud struct {
		User   map[string]any   `json:"user"`
		Orders []map[string]any `json:"orders"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ud); err != nil {
		t.Fatalf("decode user detail: %v", err)
	}
	if ud.User["email"] != "cust@example.com" {
		t.Errorf("user detail = %v, want the customer", ud.User["email"])
	}
	if len(ud.Orders) != 1 {
		t.Errorf("user detail orders = %d, want 1", len(ud.Orders))
	}

	// --- order detail: the order plus its customer -------------------------
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/orders/"+itoa(placed.ID), admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("order detail = %d (%s)", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "password_hash") {
		t.Fatal("order detail leaked password_hash")
	}
	var od struct {
		Order    map[string]any   `json:"order"`
		Customer map[string]any   `json:"customer"`
		Payments []map[string]any `json:"payments"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &od)
	if od.Order["order_code"] != placed.OrderCode {
		t.Errorf("order detail code = %v, want %s", od.Order["order_code"], placed.OrderCode)
	}
	if od.Customer["email"] != "cust@example.com" {
		t.Errorf("order detail customer = %v", od.Customer["email"])
	}
	// Gateway secrets are json:"-" on PaymentSession and must never surface.
	for _, p := range od.Payments {
		for _, secret := range []string{"token", "payment_id"} {
			if _, leaked := p[secret]; leaked {
				t.Errorf("order detail leaked payment %s", secret)
			}
		}
	}

	// --- chef detail: resolves a DEACTIVATED kitchen ------------------------
	var chefID int
	for id := range chefs.chefs {
		chefID = id
	}
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/chefs/"+itoa(chefID)+"/active", admin, `{"active":false,"reason":"support request"}`); rec.Code != http.StatusOK {
		t.Fatalf("deactivate chef = %d", rec.Code)
	}
	// The public endpoint hides it...
	if rec := do(t, srv, http.MethodGet, "/api/v2/chefs/"+itoa(chefID), "", ""); rec.Code == http.StatusOK {
		t.Errorf("public chef endpoint still resolves a deactivated kitchen (%d)", rec.Code)
	}
	// ...but support must still be able to open it.
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/chefs/"+itoa(chefID), admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin chef detail on deactivated kitchen = %d (%s)", rec.Code, rec.Body)
	}
	var cd struct {
		Chef  map[string]any   `json:"chef"`
		Owner map[string]any   `json:"owner"`
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cd)
	if cd.Chef["is_active"] != false {
		t.Errorf("chef detail is_active = %v, want false", cd.Chef["is_active"])
	}
	if cd.Owner["email"] != "chefa@example.com" {
		t.Errorf("chef detail owner = %v", cd.Owner["email"])
	}
	if len(cd.Items) != 1 {
		t.Errorf("chef detail items = %d, want 1", len(cd.Items))
	}

	// --- errors + authorization --------------------------------------------
	for _, path := range []string{"/api/v2/admin/users/9999", "/api/v2/admin/orders/9999", "/api/v2/admin/chefs/9999"} {
		if rec := do(t, srv, http.MethodGet, path, admin, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
	if rec := do(t, srv, http.MethodGet, "/api/v2/admin/users/abc", admin, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("non-numeric id = %d, want 400", rec.Code)
	}
	for _, path := range []string{"/api/v2/admin/users/3", "/api/v2/admin/orders/" + itoa(placed.ID)} {
		if rec := do(t, srv, http.MethodGet, path, cust, ""); rec.Code != http.StatusForbidden {
			t.Errorf("customer GET %s = %d, want 403", path, rec.Code)
		}
		if rec := do(t, srv, http.MethodGet, path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("anon GET %s = %d, want 401", path, rec.Code)
		}
	}
}

// Audit + chef status control + promo edit/delete (#121/#122): every admin
// mutation lands in the read-only audit log; chef status is drivable on the
// chef's behalf; deactivation requires a reason.
func TestAdminHTTP_AuditAndWrites(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, _ := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken

	// Deactivating a user requires a reason (400 without, 200 with).
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/users/2/active", admin, `{"active":false}`); rec.Code != http.StatusBadRequest {
		t.Errorf("deactivate without reason = %d, want 400", rec.Code)
	}
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/users/2/active", admin, `{"active":false,"reason":"spam"}`); rec.Code != http.StatusOK {
		t.Fatalf("deactivate with reason = %d (%s)", rec.Code, rec.Body)
	}

	// Admin drives the chef's presence + availability on their behalf.
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/chefs/1/status", admin, `{"online":false,"reason":"chef asked"}`); rec.Code != http.StatusOK {
		t.Errorf("set chef offline = %d (%s)", rec.Code, rec.Body)
	}
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/chefs/1/availability", admin, `{"accepting_orders":false}`); rec.Code != http.StatusOK {
		t.Errorf("set chef unavailable = %d (%s)", rec.Code, rec.Body)
	}
	if rec := do(t, srv, http.MethodPatch, "/api/v2/admin/chefs/9999/status", admin, `{"online":true}`); rec.Code != http.StatusNotFound {
		t.Errorf("unknown chef status = %d, want 404", rec.Code)
	}

	// Promo lifecycle: create -> edit -> delete, each audited.
	rec := do(t, srv, http.MethodPost, "/api/v2/admin/promos", admin,
		`{"code":"AUDIT10","discount_type":"percent","discount_value":10,"usage_limit":5}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create promo = %d (%s)", rec.Code, rec.Body)
	}
	var promo map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &promo)
	pid := itoa(int(promo["id"].(float64)))
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/promos/"+pid, admin,
		`{"code":"AUDIT15","discount_type":"percent","discount_value":15,"usage_limit":5}`); rec.Code != http.StatusOK {
		t.Errorf("edit promo = %d (%s)", rec.Code, rec.Body)
	}
	if rec := do(t, srv, http.MethodDelete, "/api/v2/admin/promos/"+pid, admin, ""); rec.Code != http.StatusOK {
		t.Errorf("delete promo = %d (%s)", rec.Code, rec.Body)
	}
	if rec := do(t, srv, http.MethodDelete, "/api/v2/admin/promos/9999", admin, ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete unknown promo = %d, want 404", rec.Code)
	}

	// The audit log records every one of those mutations, newest first.
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/audit", admin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("audit list = %d (%s)", rec.Code, rec.Body)
	}
	log := decodePage[domain.AuditEntry](t, rec.Body.Bytes())
	// user.set_active + chef.set_online + chef.set_accepting + promo.create +
	// promo.update + promo.delete = 6
	if log.Total != 6 {
		t.Errorf("audit total = %d, want 6 (%+v)", log.Total, log.Data)
	}
	// Every entry names the acting admin and carries an action + reason where set.
	for _, e := range log.Data {
		if e.ActorUserID == 0 || e.Action == "" || e.TargetType == "" {
			t.Errorf("incomplete audit entry: %+v", e)
		}
	}
	// Filter by action.
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/audit?action=promo.delete", admin, "")
	filtered := decodePage[domain.AuditEntry](t, rec.Body.Bytes())
	if filtered.Total != 1 || filtered.Data[0].Action != "promo.delete" {
		t.Errorf("filtered audit = %+v, want the one delete", filtered)
	}
	// The delete entry captured a before snapshot (and no after).
	if len(filtered.Data[0].Before) == 0 {
		t.Error("promo.delete audit should capture a before snapshot")
	}

	// Deactivation invalidates the chef’s previously issued session.
	if rec := do(t, srv, http.MethodGet, "/api/v2/admin/audit", chefToken, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("inactive chef reading audit = %d, want 401", rec.Code)
	}
}

// Profile editing (#123): admin edits a customer/chef on their behalf; identity
// and password are immutable; every edit is audited.
func TestAdminHTTP_ProfileEditing(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")

	chefToken, _ := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	registerCustomerToken(t, srv, "cust", "cust@example.com") // user 3

	// Edit the customer's contact + location.
	rec := do(t, srv, http.MethodPut, "/api/v2/admin/users/3", admin,
		`{"phone_number":"+90 555 111 22 33","city":"Izmir","email_notifications":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit user = %d (%s)", rec.Code, rec.Body)
	}
	var user domain.User
	_ = json.Unmarshal(rec.Body.Bytes(), &user)
	if user.City == nil || *user.City != "Izmir" || user.PhoneNumber == nil || *user.PhoneNumber != "+90 555 111 22 33" {
		t.Errorf("user not updated: %+v", user)
	}
	if user.PasswordHash != "" {
		t.Error("edit response leaked password_hash")
	}

	// Immutable fields are rejected — one explicit case per field.
	for _, body := range []string{
		`{"email":"hacked@example.com"}`,
		`{"username":"hacked"}`,
		`{"role":"admin"}`,
		`{"password":"newpass"}`,
	} {
		if rec := do(t, srv, http.MethodPut, "/api/v2/admin/users/3", admin, body); rec.Code != http.StatusBadRequest {
			t.Errorf("editing immutable field %s = %d, want 400", body, rec.Code)
		}
	}

	// Edit the chef's kitchen.
	rec = do(t, srv, http.MethodPut, "/api/v2/admin/chefs/1", admin,
		`{"business_name":"New Kitchen Name","kitchen_address":"12 New St","delivery_radius":8}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit chef = %d (%s)", rec.Code, rec.Body)
	}
	var chef domain.Chef
	_ = json.Unmarshal(rec.Body.Bytes(), &chef)
	if chef.BusinessName != "New Kitchen Name" || chef.DeliveryRadius != 8 {
		t.Errorf("chef not updated: %+v", chef)
	}
	// A blank business name is rejected.
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/chefs/1", admin, `{"business_name":"","kitchen_address":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("blank business name = %d, want 400", rec.Code)
	}
	// Unknown targets -> 404.
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/users/9999", admin, `{"city":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("edit unknown user = %d, want 404", rec.Code)
	}
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/chefs/9999", admin, `{"business_name":"x","kitchen_address":"y"}`); rec.Code != http.StatusNotFound {
		t.Errorf("edit unknown chef = %d, want 404", rec.Code)
	}

	// Non-admins cannot edit.
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/users/3", chefToken, `{"city":"x"}`); rec.Code != http.StatusForbidden {
		t.Errorf("chef editing user = %d, want 403", rec.Code)
	}

	// Both edits were audited.
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/audit?action=user.update_profile", admin, "")
	if p := decodePage[domain.AuditEntry](t, rec.Body.Bytes()); p.Total != 1 {
		t.Errorf("user.update_profile audit = %d, want 1", p.Total)
	}
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/audit?action=chef.update_profile", admin, "")
	if p := decodePage[domain.AuditEntry](t, rec.Body.Bytes()); p.Total != 1 {
		t.Errorf("chef.update_profile audit = %d, want 1", p.Total)
	}
}
