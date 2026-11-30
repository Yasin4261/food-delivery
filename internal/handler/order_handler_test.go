package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Yasin4261/food-delivery/internal/domain"
)

// fakeOrderRepo is an in-memory domain.OrderRepository for HTTP tests.
type fakeOrderRepo struct {
	items  *fakeMenuItemRepo
	promos domain.PromoRepository
	orders map[int]*domain.Order
	nextID int
	audits []*domain.AuditEntry // order-operation audit rows (#124)
}

func newFakeOrderRepo() *fakeOrderRepo {
	return &fakeOrderRepo{orders: map[int]*domain.Order{}, nextID: 1}
}

func cloneOrder(o *domain.Order, chefID int) *domain.Order {
	cp := *o
	cp.Items = make([]*domain.OrderItem, 0, len(o.Items))
	for _, it := range o.Items {
		if chefID > 0 && it.ChefID != chefID {
			continue
		}
		ic := *it
		cp.Items = append(cp.Items, &ic)
	}
	// Sub-orders stay unfiltered — the chef view shows the whole order's
	// progress while acting only on its own slice.
	cp.SubOrders = make([]*domain.SubOrder, 0, len(o.SubOrders))
	for _, s := range o.SubOrders {
		sc := *s
		cp.SubOrders = append(cp.SubOrders, &sc)
	}
	return &cp
}

func (f *fakeOrderRepo) Create(_ context.Context, o *domain.Order) error {
	o.ID = f.nextID
	f.nextID++
	for i, it := range o.Items {
		it.ID = i + 1
		it.OrderID = o.ID
	}
	f.orders[o.ID] = cloneOrder(o, 0)
	return nil
}
func (f *fakeOrderRepo) CreateCheckout(ctx context.Context, o *domain.Order, promoID int) error {
	if f.promos != nil && promoID != 0 {
		if err := f.promos.Redeem(ctx, promoID); err != nil {
			return err
		}
	}
	if f.items != nil {
		for _, line := range o.Items {
			item, err := f.items.FindByID(ctx, line.MenuItemID)
			if err != nil {
				return err
			}
			if !item.IsUnlimited {
				if err := f.items.DecrementStock(ctx, line.MenuItemID, line.Quantity); err != nil {
					return err
				}
			}
		}
	}
	return f.Create(ctx, o)
}

func (f *fakeOrderRepo) FindByID(_ context.Context, id int) (*domain.Order, error) {
	if o, ok := f.orders[id]; ok {
		return cloneOrder(o, 0), nil
	}
	return nil, domain.ErrOrderNotFound
}
func (f *fakeOrderRepo) ListByUser(_ context.Context, userID, limit, offset int) ([]*domain.Order, int, error) {
	out := make([]*domain.Order, 0)
	for _, o := range f.orders {
		if o.UserID == userID {
			out = append(out, cloneOrder(o, 0))
		}
	}
	return out, len(out), nil
}
func (f *fakeOrderRepo) ListByChef(_ context.Context, chefID, limit, offset int) ([]*domain.Order, int, error) {
	out := make([]*domain.Order, 0)
	for _, o := range f.orders {
		if o.HasChef(chefID) {
			out = append(out, cloneOrder(o, chefID))
		}
	}
	return out, len(out), nil
}
func (f *fakeOrderRepo) UpdateStatus(_ context.Context, o *domain.Order) error {
	stored, ok := f.orders[o.ID]
	if !ok {
		return domain.ErrOrderNotFound
	}
	stored.Status = o.Status
	stored.PaymentStatus = o.PaymentStatus
	stored.ActualDeliveryTime = o.ActualDeliveryTime
	stored.CancelledAt = o.CancelledAt
	// Delivery snapshot edits (#124).
	stored.DeliveryAddress = o.DeliveryAddress
	stored.DeliveryCity = o.DeliveryCity
	stored.CustomerNotes = o.CustomerNotes
	for _, s := range o.SubOrders {
		if ss := stored.SubOrderFor(s.ChefID); ss != nil {
			ss.Status = s.Status
		}
	}
	return nil
}
func (f *fakeOrderRepo) UpdateStatusAudited(ctx context.Context, o *domain.Order, e *domain.AuditEntry) error {
	if err := f.UpdateStatus(ctx, o); err != nil {
		return err
	}
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeOrderRepo) UpdateSubOrder(ctx context.Context, o *domain.Order, _ *domain.SubOrder) error {
	return f.UpdateStatus(ctx, o)
}
func (f *fakeOrderRepo) UpdateSubOrderAudited(ctx context.Context, o *domain.Order, sub *domain.SubOrder, e *domain.AuditEntry) error {
	if err := f.UpdateSubOrder(ctx, o, sub); err != nil {
		return err
	}
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeOrderRepo) CountActiveByUser(_ context.Context, userID int) (int, error) {
	n := 0
	for _, o := range f.orders {
		if o.UserID == userID && o.Status != "delivered" && o.Status != "cancelled" {
			n++
		}
	}
	return n, nil
}
func (f *fakeOrderRepo) CountPendingByChef(_ context.Context, chefID int) (int, error) {
	n := 0
	for _, o := range f.orders {
		if s := o.SubOrderFor(chefID); s != nil && s.Status == "pending" {
			n++
		}
	}
	return n, nil
}

// seedChefWithItem registers a chef, opens a profile and publishes a menu with
// one limited-stock dish. It returns the chef's token and the dish id.
func seedChefWithItem(t *testing.T, srv http.Handler, username, email string) (token string, itemID int) {
	t.Helper()
	token = registerAndToken(t, srv, username, email)
	createChefProfile(t, srv, token)
	menuRec := do(t, srv, http.MethodPost, "/api/v2/menus", token, `{"name":"Dinner"}`)
	if menuRec.Code != http.StatusCreated {
		t.Fatalf("seed menu = %d (%s)", menuRec.Code, menuRec.Body)
	}
	var menu domain.Menu
	_ = json.Unmarshal(menuRec.Body.Bytes(), &menu)
	rec := do(t, srv, http.MethodPost, "/api/v2/menu-items", token,
		`{"menu_id":`+itoa(menu.ID)+`,"name":"Soup","price":5,"available_quantity":10}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed item = %d (%s)", rec.Code, rec.Body)
	}
	var item domain.MenuItem
	_ = json.Unmarshal(rec.Body.Bytes(), &item)
	return token, item.ID
}

func TestOrder_TipOnTotal(t *testing.T) {
	srv := newTestServer()
	_, itemID := seedChefWithItem(t, srv, "cheft", "cheft@example.com")
	customer := registerCustomerToken(t, srv, "custt", "custt@example.com")

	body := `{"delivery_address":"1 St","payment_method":"cash","tip":4,"items":[{"menu_item_id":` +
		itoa(itemID) + `,"quantity":2}]}` // subtotal 10 + tip 4
	rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("place order = %d, want 201 (%s)", rec.Code, rec.Body)
	}
	var order domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &order)
	if order.Tip != 4 || order.TotalPrice != 14 {
		t.Errorf("tip/total = %v/%v, want 4/14", order.Tip, order.TotalPrice)
	}
	if len(order.SubOrders) != 1 || order.SubOrders[0].Tip != 4 {
		t.Errorf("sub-order tip = %v, want 4", order.SubOrders)
	}
}

func TestOrder_FullLifecycle(t *testing.T) {
	srv := newTestServer()
	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")

	// Place an order for 2 units.
	body := `{"delivery_address":"123 St","payment_method":"cash","items":[{"menu_item_id":` +
		itoa(itemID) + `,"quantity":2}]}`
	rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("place order = %d, want 201 (%s)", rec.Code, rec.Body)
	}
	var order domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &order)
	if order.ID == 0 || order.Status != domain.OrderStatusPending {
		t.Fatalf("unexpected order: %+v", order)
	}
	if order.TotalPrice != 10 || len(order.Items) != 1 || order.Items[0].ChefID != 1 {
		t.Errorf("order totals/items wrong: %+v", order)
	}

	// Stock was decremented 10 -> 8.
	rec = do(t, srv, http.MethodGet, "/api/v2/menus/1/items", "", "")
	items := decodePage[domain.MenuItem](t, rec.Body.Bytes()).Data
	if len(items) != 1 || items[0].AvailableQuantity == nil || *items[0].AvailableQuantity != 8 {
		t.Errorf("stock not decremented: %+v", items)
	}

	// Customer can read it; a different customer cannot.
	if rec := do(t, srv, http.MethodGet, "/api/v2/orders/1", customer, ""); rec.Code != http.StatusOK {
		t.Errorf("owner get order = %d, want 200", rec.Code)
	}
	other := registerCustomerToken(t, srv, "other", "other@example.com")
	if rec := do(t, srv, http.MethodGet, "/api/v2/orders/1", other, ""); rec.Code != http.StatusForbidden {
		t.Errorf("non-owner get order = %d, want 403", rec.Code)
	}

	// Chef sees the order scoped to their items and advances it.
	rec = do(t, srv, http.MethodGet, "/api/v2/chef/orders", chefToken, "")
	chefOrders := decodePage[domain.Order](t, rec.Body.Bytes()).Data
	if rec.Code != http.StatusOK || len(chefOrders) != 1 || len(chefOrders[0].Items) != 1 {
		t.Fatalf("chef orders = %d/%d, want 200/1", rec.Code, len(chefOrders))
	}

	for _, action := range []string{"confirm", "preparing", "ready", "delivering", "delivered"} {
		rec := do(t, srv, http.MethodPost, "/api/v2/chef/orders/1/status", chefToken, `{"action":"`+action+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("action %q = %d, want 200 (%s)", action, rec.Code, rec.Body)
		}
	}

	// Delivered cash order settles to paid (counts toward chef earnings).
	rec = do(t, srv, http.MethodGet, "/api/v2/orders/1", customer, "")
	var delivered domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &delivered)
	if delivered.PaymentStatus != "paid" {
		t.Errorf("delivered cash payment_status = %q, want paid", delivered.PaymentStatus)
	}

	// An illegal transition (confirm after delivered) is rejected.
	if rec := do(t, srv, http.MethodPost, "/api/v2/chef/orders/1/status", chefToken, `{"action":"confirm"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("confirm after delivered = %d, want 422", rec.Code)
	}
	// Cancelling a delivered order is rejected.
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders/1/cancel", customer, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("cancel delivered = %d, want 422", rec.Code)
	}
}

func TestNotifications_Summary(t *testing.T) {
	srv := newTestServer()

	// Auth required.
	if rec := do(t, srv, http.MethodGet, "/api/v2/notifications/summary", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous summary = %d, want 401", rec.Code)
	}

	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")

	summary := func(token string) (active, pending int) {
		t.Helper()
		rec := do(t, srv, http.MethodGet, "/api/v2/notifications/summary", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("summary = %d (%s)", rec.Code, rec.Body)
		}
		var s struct {
			Active  int `json:"active_orders"`
			Pending int `json:"pending_chef_orders"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &s)
		return s.Active, s.Pending
	}

	// Clean slate: everything zero.
	if a, p := summary(customer); a != 0 || p != 0 {
		t.Errorf("fresh customer summary = %d/%d, want 0/0", a, p)
	}
	if a, p := summary(chefToken); a != 0 || p != 0 {
		t.Errorf("fresh chef summary = %d/%d, want 0/0", a, p)
	}

	// Customer places an order -> customer active 1, chef pending 1.
	body := `{"delivery_address":"x","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body); rec.Code != http.StatusCreated {
		t.Fatalf("place = %d (%s)", rec.Code, rec.Body)
	}
	if a, _ := summary(customer); a != 1 {
		t.Errorf("customer active = %d, want 1", a)
	}
	if _, p := summary(chefToken); p != 1 {
		t.Errorf("chef pending = %d, want 1", p)
	}

	// Chef accepts -> no longer pending for the chef, still active for the customer.
	if rec := do(t, srv, http.MethodPost, "/api/v2/chef/orders/1/status", chefToken, `{"action":"confirm"}`); rec.Code != http.StatusOK {
		t.Fatalf("confirm = %d", rec.Code)
	}
	if _, p := summary(chefToken); p != 0 {
		t.Errorf("chef pending after confirm = %d, want 0", p)
	}
	if a, _ := summary(customer); a != 1 {
		t.Errorf("customer active after confirm = %d, want 1", a)
	}

	// Delivered -> customer active back to 0.
	for _, action := range []string{"preparing", "ready", "delivering", "delivered"} {
		_ = do(t, srv, http.MethodPost, "/api/v2/chef/orders/1/status", chefToken, `{"action":"`+action+`"}`)
	}
	if a, _ := summary(customer); a != 0 {
		t.Errorf("customer active after delivery = %d, want 0", a)
	}
}

func TestOrder_CustomerCancelWhilePending(t *testing.T) {
	srv := newTestServer()
	_, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")

	body := `{"delivery_address":"123 St","payment_method":"card","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body); rec.Code != http.StatusCreated {
		t.Fatalf("place = %d (%s)", rec.Code, rec.Body)
	}
	rec := do(t, srv, http.MethodPost, "/api/v2/orders/1/cancel", customer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel = %d, want 200 (%s)", rec.Code, rec.Body)
	}
	var order domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &order)
	if order.Status != domain.OrderStatusCancelled {
		t.Errorf("status = %q, want cancelled", order.Status)
	}
}

func TestOrder_GuardsAndValidation(t *testing.T) {
	srv := newTestServer()
	_, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")

	// No token -> 401.
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", "", `{}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("place without token = %d, want 401", rec.Code)
	}
	// Customer cannot use chef-only endpoints -> 403.
	if rec := do(t, srv, http.MethodGet, "/api/v2/chef/orders", customer, ""); rec.Code != http.StatusForbidden {
		t.Errorf("customer chef orders = %d, want 403", rec.Code)
	}

	// Empty cart -> 422.
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer,
		`{"delivery_address":"x","payment_method":"cash","items":[]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty cart = %d, want 422", rec.Code)
	}
	// Bad payment method -> 400.
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer,
		`{"delivery_address":"x","payment_method":"bitcoin","items":[{"menu_item_id":`+itoa(itemID)+`,"quantity":1}]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad payment method = %d, want 400", rec.Code)
	}
	// Ordering more than in stock -> 422.
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer,
		`{"delivery_address":"x","payment_method":"cash","items":[{"menu_item_id":`+itoa(itemID)+`,"quantity":999}]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("over-stock order = %d, want 422", rec.Code)
	}
}

func TestOrder_ChefCannotAdvanceUnrelatedOrder(t *testing.T) {
	srv := newTestServer()
	_, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")
	body := `{"delivery_address":"x","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
	if rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body); rec.Code != http.StatusCreated {
		t.Fatalf("place = %d (%s)", rec.Code, rec.Body)
	}

	// A second chef (no items in the order) cannot advance it.
	chefB := registerAndToken(t, srv, "chefb", "chefb@example.com")
	createChefProfile(t, srv, chefB)
	if rec := do(t, srv, http.MethodPost, "/api/v2/chef/orders/1/status", chefB, `{"action":"confirm"}`); rec.Code != http.StatusForbidden {
		t.Errorf("unrelated chef advance = %d, want 403", rec.Code)
	}
}

// itoa is a tiny local int-to-string to keep request bodies readable.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// Admin order support operations (#124) over the real router: force a slice,
// edit the delivery snapshot, cancel, each admin-only and audited; illegal
// moves are 422.
func TestAdminHTTP_OrderOperations(t *testing.T) {
	srv, _, users := newTestServerWithRepos()
	chefToken, itemID := seedChefWithItem(t, srv, "chefa", "chefa@example.com")
	_ = chefToken
	admin := registerCustomerToken(t, srv, "boss", "boss@example.com")
	promoteAdmin(t, users, "boss@example.com")
	admin = loginToken(t, srv, "boss@example.com")
	customer := registerCustomerToken(t, srv, "cust", "cust@example.com")

	place := func() int {
		body := `{"delivery_address":"1 St","payment_method":"cash","items":[{"menu_item_id":` + itoa(itemID) + `,"quantity":1}]}`
		rec := do(t, srv, http.MethodPost, "/api/v2/orders", customer, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("place = %d (%s)", rec.Code, rec.Body)
		}
		var o domain.Order
		_ = json.Unmarshal(rec.Body.Bytes(), &o)
		return o.ID
	}

	// Force the chef's slice to confirmed (chef 1).
	oid := place()
	body := `{"chef_id":1,"action":"confirm","reason":"unstick"}`
	rec := do(t, srv, http.MethodPost, "/api/v2/admin/orders/"+itoa(oid)+"/status", admin, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("force status = %d (%s)", rec.Code, rec.Body)
	}
	var forced domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &forced)
	if forced.Status != "confirmed" {
		t.Errorf("order status = %q, want confirmed", forced.Status)
	}
	// Illegal jump -> 422.
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/orders/"+itoa(oid)+"/status", admin, `{"chef_id":1,"action":"delivered","reason":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("illegal force = %d, want 422", rec.Code)
	}

	// Edit the delivery snapshot (pre-delivery).
	if rec := do(t, srv, http.MethodPut, "/api/v2/admin/orders/"+itoa(oid)+"/delivery", admin, `{"delivery_address":"9 Corrected Ave","delivery_city":"Izmir","reason":"typo"}`); rec.Code != http.StatusOK {
		t.Errorf("edit delivery = %d (%s)", rec.Code, rec.Body)
	}

	// Cancel a fresh order (pending -> cancelled).
	oid2 := place()
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/orders/"+itoa(oid2)+"/cancel", admin, `{"reason":"customer request"}`); rec.Code != http.StatusOK {
		t.Fatalf("cancel = %d (%s)", rec.Code, rec.Body)
	}
	rec = do(t, srv, http.MethodGet, "/api/v2/orders/"+itoa(oid2), customer, "")
	var cancelled domain.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &cancelled)
	if cancelled.Status != "cancelled" {
		t.Errorf("order not cancelled: %q", cancelled.Status)
	}

	// Every operation is in the audit log (force + edit + cancel = 3 order rows).
	rec = do(t, srv, http.MethodGet, "/api/v2/admin/audit?target_type=order", admin, "")
	log := decodePage[domain.AuditEntry](t, rec.Body.Bytes())
	if log.Total != 3 {
		t.Errorf("order audit entries = %d, want 3 (%+v)", log.Total, log.Data)
	}

	// Admin-only.
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/orders/"+itoa(place())+"/cancel", customer, `{"reason":"x"}`); rec.Code != http.StatusForbidden {
		t.Errorf("customer cancel = %d, want 403", rec.Code)
	}
	// Unknown order -> 404.
	if rec := do(t, srv, http.MethodPost, "/api/v2/admin/orders/99999/cancel", admin, `{"reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("cancel unknown = %d, want 404", rec.Code)
	}
}
