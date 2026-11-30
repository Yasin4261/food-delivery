package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Yasin4261/food-delivery/internal/domain"
)

// OrderRepository is the PostgreSQL adapter for domain.OrderRepository. Order
// creation spans two tables, so it runs in a transaction.
type OrderRepository struct {
	db *sql.DB
}

// NewOrderRepository builds an OrderRepository.
func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

const orderColumns = `
	id, order_code, user_id,
	subtotal, delivery_fee, service_fee, tax, discount, tip, total_price,
	status, payment_method, payment_status, promo_code,
	delivery_address, delivery_city, delivery_latitude, delivery_longitude,
	estimated_delivery_time, actual_delivery_time,
	customer_notes, chef_notes, delivery_notes,
	created_at, updated_at, cancelled_at`

func scanOrder(s interface{ Scan(...any) error }) (*domain.Order, error) {
	o := &domain.Order{}
	err := s.Scan(
		&o.ID, &o.OrderCode, &o.UserID,
		&o.Subtotal, &o.DeliveryFee, &o.ServiceFee, &o.Tax, &o.Discount, &o.Tip, &o.TotalPrice,
		&o.Status, &o.PaymentMethod, &o.PaymentStatus, &o.PromoCode,
		&o.DeliveryAddress, &o.DeliveryCity, &o.DeliveryLatitude, &o.DeliveryLongitude,
		&o.EstimatedDeliveryTime, &o.ActualDeliveryTime,
		&o.CustomerNotes, &o.ChefNotes, &o.DeliveryNotes,
		&o.CreatedAt, &o.UpdatedAt, &o.CancelledAt,
	)
	return o, err
}

const orderItemColumns = `
	id, order_id, menu_item_id, chef_id, item_name, quantity, unit_price, subtotal,
	special_instructions, created_at`

const subOrderColumns = `
	s.id, s.order_id, s.chef_id, s.status, s.subtotal, s.delivery_fee, s.commission, s.tip,
	s.created_at, s.updated_at, c.business_name`

func scanSubOrder(s interface{ Scan(...any) error }) (*domain.SubOrder, error) {
	so := &domain.SubOrder{}
	err := s.Scan(
		&so.ID, &so.OrderID, &so.ChefID, &so.Status, &so.Subtotal, &so.DeliveryFee, &so.Commission, &so.Tip,
		&so.CreatedAt, &so.UpdatedAt, &so.ChefName,
	)
	return so, err
}

func scanOrderItem(s interface{ Scan(...any) error }) (*domain.OrderItem, error) {
	it := &domain.OrderItem{}
	err := s.Scan(
		&it.ID, &it.OrderID, &it.MenuItemID, &it.ChefID, &it.ItemName, &it.Quantity,
		&it.UnitPrice, &it.Subtotal, &it.SpecialInstructions, &it.CreatedAt,
	)
	return it, err
}

// Create persists an order and its items in one transaction.
func (r *OrderRepository) Create(ctx context.Context, o *domain.Order) error {
	return r.create(ctx, o, false, 0)
}

func (r *OrderRepository) CreateCheckout(ctx context.Context, o *domain.Order, promoID int) error {
	return r.create(ctx, o, true, promoID)
}

func (r *OrderRepository) create(ctx context.Context, o *domain.Order, checkout bool, promoID int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if checkout {
		if err := reserveCheckoutStock(ctx, tx, o.Items); err != nil {
			return err
		}
		if promoID != 0 {
			promo, err := scanPromo(tx.QueryRowContext(ctx, `SELECT `+promoColumns+` FROM promo_codes WHERE id = $1 FOR UPDATE`, promoID))
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrPromoNotFound
			}
			if err != nil {
				return fmt.Errorf("lock checkout promo: %w", err)
			}
			if err := promo.Redeemable(o.Subtotal, time.Now()); err != nil {
				return err
			}
			if o.PromoCode == nil || promo.Code != *o.PromoCode || promo.DiscountFor(o.Subtotal) != o.Discount {
				return domain.ErrPromoNotRedeemable
			}
			if err := redeemPromo(ctx, tx, promoID); err != nil {
				return err
			}
		}
	}

	orderQuery := `
		INSERT INTO orders (
			order_code, user_id,
			subtotal, delivery_fee, service_fee, tax, discount, tip, total_price,
			status, payment_method, payment_status, promo_code,
			delivery_address, delivery_city, delivery_latitude, delivery_longitude,
			customer_notes
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		RETURNING id, created_at, updated_at`

	err = tx.QueryRowContext(
		ctx, orderQuery,
		o.OrderCode, o.UserID,
		o.Subtotal, o.DeliveryFee, o.ServiceFee, o.Tax, o.Discount, o.Tip, o.TotalPrice,
		o.Status, o.PaymentMethod, o.PaymentStatus, o.PromoCode,
		o.DeliveryAddress, o.DeliveryCity, o.DeliveryLatitude, o.DeliveryLongitude,
		o.CustomerNotes,
	).Scan(&o.ID, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create order: %w", err)
	}

	itemQuery := `
		INSERT INTO order_items (
			order_id, menu_item_id, chef_id, item_name, quantity, unit_price, subtotal, special_instructions
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`

	for _, it := range o.Items {
		it.OrderID = o.ID
		err = tx.QueryRowContext(
			ctx, itemQuery,
			it.OrderID, it.MenuItemID, it.ChefID, it.ItemName, it.Quantity, it.UnitPrice, it.Subtotal, it.SpecialInstructions,
		).Scan(&it.ID, &it.CreatedAt)
		if err != nil {
			return fmt.Errorf("create order item: %w", err)
		}
	}

	subQuery := `
		INSERT INTO sub_orders (order_id, chef_id, status, subtotal, delivery_fee, commission, tip)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`

	for _, s := range o.SubOrders {
		s.OrderID = o.ID
		err = tx.QueryRowContext(ctx, subQuery, s.OrderID, s.ChefID, s.Status, s.Subtotal, s.DeliveryFee, s.Commission, s.Tip).
			Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
		if err != nil {
			return fmt.Errorf("create sub-order: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit order: %w", err)
	}
	return nil
}

// reserveCheckoutStock locks rows in id order so overlapping carts cannot lock
// the same items in opposite orders. Repeated cart lines share one quantity.
func reserveCheckoutStock(ctx context.Context, tx *sql.Tx, items []*domain.OrderItem) error {
	quantities := make(map[int]int64, len(items))
	for _, item := range items {
		const maxStock = 1<<31 - 1 // available_quantity is a PostgreSQL integer
		quantity := min(int64(item.Quantity), maxStock+1)
		quantities[item.MenuItemID] = min(quantities[item.MenuItemID]+quantity, maxStock+1)
	}
	for _, id := range slices.Sorted(maps.Keys(quantities)) {
		var active, available, unlimited bool
		err := tx.QueryRowContext(ctx, `
            SELECT is_active, is_available, is_unlimited FROM menu_items WHERE id = $1 FOR UPDATE`, id).
			Scan(&active, &available, &unlimited)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (!active || !available) {
			return domain.ErrItemNotOrderable
		}
		if err != nil {
			return fmt.Errorf("lock checkout item: %w", err)
		}
		if !unlimited {
			if err := decrementStock(ctx, tx, id, quantities[id]); err != nil {
				return err
			}
		}
	}
	return nil
}

// FindByID returns an order with all of its items.
func (r *OrderRepository) FindByID(ctx context.Context, id int) (*domain.Order, error) {
	row := r.db.QueryRowContext(ctx, `SELECT`+orderColumns+` FROM orders WHERE id = $1`, id)
	o, err := scanOrder(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}

	items, err := r.loadItems(ctx, o.ID, 0)
	if err != nil {
		return nil, err
	}
	o.Items = items
	if o.SubOrders, err = r.loadSubOrders(ctx, o.ID); err != nil {
		return nil, err
	}
	return o, nil
}

// ListByUser returns a page of a customer's orders, newest first, each with all
// items, plus the total order count.
func (r *OrderRepository) ListByUser(ctx context.Context, userID, limit, offset int) ([]*domain.Order, int, error) {
	query := `SELECT` + orderColumns + `
		FROM orders WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := r.db.QueryContext(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders by user: %w", err)
	}
	orders, err := collectOrders(rows)
	if err != nil {
		return nil, 0, err
	}
	for _, o := range orders {
		if o.Items, err = r.loadItems(ctx, o.ID, 0); err != nil {
			return nil, 0, err
		}
		if o.SubOrders, err = r.loadSubOrders(ctx, o.ID); err != nil {
			return nil, 0, err
		}
	}
	total, err := r.countOrders(ctx, `SELECT count(*) FROM orders WHERE user_id = $1`, userID)
	return orders, total, err
}

// ListByChef returns a page of orders containing the chef's items, newest
// first (items filtered to that chef), plus the total count.
func (r *OrderRepository) ListByChef(ctx context.Context, chefID, limit, offset int) ([]*domain.Order, int, error) {
	query := `SELECT` + orderColumns + `
		FROM orders o
		WHERE EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id = o.id AND oi.chef_id = $1)
		ORDER BY o.created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := r.db.QueryContext(ctx, query, chefID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders by chef: %w", err)
	}
	orders, err := collectOrders(rows)
	if err != nil {
		return nil, 0, err
	}
	for _, o := range orders {
		if o.Items, err = r.loadItems(ctx, o.ID, chefID); err != nil {
			return nil, 0, err
		}
		// The chef view keeps every sub-order visible (progress of the whole
		// order), but the caller acts only on their own via SubOrderFor.
		if o.SubOrders, err = r.loadSubOrders(ctx, o.ID); err != nil {
			return nil, 0, err
		}
	}
	total, err := r.countOrders(ctx,
		`SELECT count(*) FROM orders o WHERE EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id = o.id AND oi.chef_id = $1)`, chefID)
	return orders, total, err
}

// CountActiveByUser counts a customer's in-flight orders (not delivered or
// cancelled).
func (r *OrderRepository) CountActiveByUser(ctx context.Context, userID int) (int, error) {
	return r.countOrders(ctx, `
		SELECT count(*) FROM orders
		WHERE user_id = $1 AND status NOT IN ('delivered', 'cancelled')`, userID)
}

// CountPendingByChef counts sub-orders awaiting the chef's accept/decline —
// the chef's own slices, not whole orders.
func (r *OrderRepository) CountPendingByChef(ctx context.Context, chefID int) (int, error) {
	return r.countOrders(ctx, `
		SELECT count(*) FROM sub_orders
		WHERE chef_id = $1 AND status = 'pending'`, chefID)
}

func (r *OrderRepository) countOrders(ctx context.Context, query string, arg any) (int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, query, arg).Scan(&total); err != nil {
		return 0, fmt.Errorf("count orders: %w", err)
	}
	return total, nil
}

// UpdateStatus persists the mutable fields touched by a transition, together
// with the statuses of the order's loaded sub-orders (a customer cancel
// touches every one), in a single transaction.
func (r *OrderRepository) UpdateStatus(ctx context.Context, o *domain.Order) error {
	return r.updateStatus(ctx, o, nil)
}

// UpdateStatusAudited is UpdateStatus that also writes an admin audit row in the
// same transaction (#124) — the order change and its trail commit together.
func (r *OrderRepository) UpdateStatusAudited(ctx context.Context, o *domain.Order, e *domain.AuditEntry) error {
	return r.updateStatus(ctx, o, e)
}

func (r *OrderRepository) updateStatus(ctx context.Context, o *domain.Order, e *domain.AuditEntry) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := updateOrderRow(ctx, tx, o); err != nil {
		return err
	}
	for _, s := range o.SubOrders {
		if err := updateSubOrderRow(ctx, tx, s); err != nil {
			return err
		}
	}
	if e != nil {
		if err := insertAudit(ctx, tx, e); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit order status: %w", err)
	}
	return nil
}

// UpdateSubOrder persists one sub-order's transition plus the parent's derived
// status atomically. The order row is locked first so two chefs advancing the
// same order concurrently serialise, and the derived status is recomputed from
// the *current* sub-order rows inside the lock — the caller's pre-read
// snapshot may be stale by the time the lock is granted. The rules themselves
// stay in the domain (SyncStatusFromSubOrders / SettleCashOnDelivery); this
// only refreshes their inputs.
func (r *OrderRepository) UpdateSubOrder(ctx context.Context, o *domain.Order, sub *domain.SubOrder) error {
	return r.updateSubOrder(ctx, o, sub, nil)
}

// UpdateSubOrderAudited is UpdateSubOrder that also writes an admin audit row in
// the same transaction (#124).
func (r *OrderRepository) UpdateSubOrderAudited(ctx context.Context, o *domain.Order, sub *domain.SubOrder, e *domain.AuditEntry) error {
	return r.updateSubOrder(ctx, o, sub, e)
}

func (r *OrderRepository) updateSubOrder(ctx context.Context, o *domain.Order, sub *domain.SubOrder, e *domain.AuditEntry) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var locked int
	err = tx.QueryRowContext(ctx, `SELECT id FROM orders WHERE id = $1 FOR UPDATE`, o.ID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("lock order: %w", err)
	}

	if err := updateSubOrderRow(ctx, tx, sub); err != nil {
		return err
	}

	// Refresh sibling sub-order statuses under the lock (our own write above
	// is visible here too) and re-derive the order-level status from them.
	rows, err := tx.QueryContext(ctx, `SELECT chef_id, status FROM sub_orders WHERE order_id = $1`, o.ID)
	if err != nil {
		return fmt.Errorf("refresh sub-orders: %w", err)
	}
	fresh := map[int]string{}
	for rows.Next() {
		var chefID int
		var status string
		if err := rows.Scan(&chefID, &status); err != nil {
			rows.Close()
			return fmt.Errorf("scan sub-order status: %w", err)
		}
		fresh[chefID] = status
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("refresh sub-orders: %w", err)
	}
	for _, s := range o.SubOrders {
		if status, ok := fresh[s.ChefID]; ok {
			s.Status = status
		}
	}
	o.SyncStatusFromSubOrders()
	o.SettleCashOnDelivery()

	if err := updateOrderRow(ctx, tx, o); err != nil {
		return err
	}
	if e != nil {
		if err := insertAudit(ctx, tx, e); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sub-order: %w", err)
	}
	return nil
}

func updateOrderRow(ctx context.Context, tx *sql.Tx, o *domain.Order) error {
	query := `
		UPDATE orders
		SET status = $2, payment_status = $3, actual_delivery_time = $4, cancelled_at = $5,
		    estimated_delivery_time = $6, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`

	err := tx.QueryRowContext(
		ctx, query,
		o.ID, o.Status, o.PaymentStatus, o.ActualDeliveryTime, o.CancelledAt, o.EstimatedDeliveryTime,
	).Scan(&o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	return nil
}

func updateSubOrderRow(ctx context.Context, tx *sql.Tx, s *domain.SubOrder) error {
	err := tx.QueryRowContext(ctx, `
		UPDATE sub_orders SET status = $2, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`, s.ID, s.Status).Scan(&s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("update sub-order status: %w", err)
	}
	return nil
}

// loadItems returns an order's items. When chefID > 0 the result is filtered to
// that chef (chef-scoped views).
func (r *OrderRepository) loadItems(ctx context.Context, orderID, chefID int) ([]*domain.OrderItem, error) {
	query := `SELECT` + orderItemColumns + ` FROM order_items WHERE order_id = $1`
	args := []any{orderID}
	if chefID > 0 {
		query += ` AND chef_id = $2`
		args = append(args, chefID)
	}
	query += ` ORDER BY id`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load order items: %w", err)
	}
	defer rows.Close()

	items := make([]*domain.OrderItem, 0)
	for rows.Next() {
		it, err := scanOrderItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// loadSubOrders returns an order's sub-orders (with the chef's business name
// for display), in creation order.
func (r *OrderRepository) loadSubOrders(ctx context.Context, orderID int) ([]*domain.SubOrder, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT`+subOrderColumns+`
		FROM sub_orders s
		JOIN chefs c ON c.id = s.chef_id
		WHERE s.order_id = $1
		ORDER BY s.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("load sub-orders: %w", err)
	}
	defer rows.Close()

	subs := make([]*domain.SubOrder, 0)
	for rows.Next() {
		s, err := scanSubOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan sub-order: %w", err)
		}
		subs = append(subs, s)
	}
	return subs, rows.Err()
}

func collectOrders(rows *sql.Rows) ([]*domain.Order, error) {
	defer rows.Close()
	orders := make([]*domain.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}
