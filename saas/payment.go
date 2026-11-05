//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Payment statuses.
const (
	PaymentPending  = "pending"
	PaymentPaid     = "paid"
	PaymentFailed   = "failed"
	PaymentRefunded = "refunded"
)

// Payment providers.
const (
	ProviderMock    = "mock"
	ProviderAlipay  = "alipay"
	ProviderWechat  = "wechat"
	ProviderStripe  = "stripe"
)

// Payment represents a payment transaction.
type Payment struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenantId"`
	Amount            int        `json:"amount"` // in cents
	Currency          string     `json:"currency"`
	Status            string     `json:"status"`
	Provider          string     `json:"provider"`
	ProviderPaymentID string     `json:"providerPaymentId,omitempty"`
	Description       string     `json:"description,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	PaidAt            *time.Time `json:"paidAt,omitempty"`
}

// PaymentProvider abstracts payment gateway integration.
type PaymentProvider interface {
	// CreatePayment creates a payment order and returns the provider's payment ID and checkout URL.
	CreatePayment(payment *Payment) (providerPaymentID, checkoutURL string, err error)
	// QueryPayment queries the payment status from the provider.
	QueryPayment(providerPaymentID string) (status string, err error)
	// RefundPayment initiates a refund.
	RefundPayment(providerPaymentID string, amount int) error
}

// MockProvider is a mock payment provider for development/testing.
type MockProvider struct{}

func (MockProvider) CreatePayment(payment *Payment) (string, string, error) {
	mockID := "mock_" + uuid.New().String()[:16]
	checkoutURL := fmt.Sprintf("/mock-checkout?payment_id=%s&amount=%d", mockID, payment.Amount)
	return mockID, checkoutURL, nil
}

func (MockProvider) QueryPayment(providerPaymentID string) (string, error) {
	return PaymentPaid, nil // mock always succeeds
}

func (MockProvider) RefundPayment(providerPaymentID string, amount int) error {
	return nil
}

// CreatePayment creates a new payment record and initiates payment with the provider.
func (db *DB) CreatePayment(tenantID string, amount int, currency, provider, description string) (*Payment, string, error) {
	if amount <= 0 {
		return nil, "", errors.New("amount must be positive")
	}
	p := &Payment{
		ID:          uuid.New().String(),
		TenantID:    tenantID,
		Amount:      amount,
		Currency:    currency,
		Status:      PaymentPending,
		Provider:    provider,
		Description: description,
		CreatedAt:   now(),
	}
	_, err := db.Exec(
		`INSERT INTO payments (id, tenant_id, amount, currency, status, provider, description, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.TenantID, p.Amount, p.Currency, p.Status, p.Provider, p.Description, p.CreatedAt,
	)
	if err != nil {
		return nil, "", err
	}

	// Initiate payment with provider
	prov := getProvider(provider)
	providerID, checkoutURL, err := prov.CreatePayment(p)
	if err != nil {
		p.Status = PaymentFailed
		db.Exec(`UPDATE payments SET status = ? WHERE id = ?`, PaymentFailed, p.ID)
		return nil, "", err
	}
	p.ProviderPaymentID = providerID
	db.Exec(`UPDATE payments SET provider_payment_id = ? WHERE id = ?`, providerID, p.ID)

	return p, checkoutURL, nil
}

// ConfirmPayment marks a payment as paid and activates/extends the subscription.
func (db *DB) ConfirmPayment(paymentID string) error {
	p, err := db.GetPayment(paymentID)
	if err != nil {
		return err
	}
	if p.Status == PaymentPaid {
		return nil // already paid
	}

	now := now()
	_, err = db.Exec(`UPDATE payments SET status = ?, paid_at = ? WHERE id = ?`, PaymentPaid, now, paymentID)
	if err != nil {
		return err
	}

	// Determine plan from amount
	plan := PlanPro
	for pName, price := range PlanPrices {
		if p.Amount == price {
			plan = pName
			break
		}
	}

	// Activate/extend subscription
	return db.UpdateSubscriptionPlan(p.TenantID, plan)
}

// GetPayment retrieves a payment by ID.
func (db *DB) GetPayment(id string) (*Payment, error) {
	p := &Payment{}
	var paidAt sql.NullTime
	var providerID, desc sql.NullString
	err := db.QueryRow(
		`SELECT id, tenant_id, amount, currency, status, provider, provider_payment_id, description, created_at, paid_at FROM payments WHERE id = ?`, id,
	).Scan(&p.ID, &p.TenantID, &p.Amount, &p.Currency, &p.Status, &p.Provider, &providerID, &desc, &p.CreatedAt, &paidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("payment not found")
	}
	if providerID.Valid {
		p.ProviderPaymentID = providerID.String
	}
	if desc.Valid {
		p.Description = desc.String
	}
	if paidAt.Valid {
		t := paidAt.Time
		p.PaidAt = &t
	}
	return p, err
}

// ListPayments returns all payments for a tenant.
func (db *DB) ListPayments(tenantID string) ([]*Payment, error) {
	rows, err := db.Query(
		`SELECT id, tenant_id, amount, currency, status, provider, provider_payment_id, description, created_at, paid_at FROM payments WHERE tenant_id = ? ORDER BY created_at DESC`,
		tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Payment
	for rows.Next() {
		p := &Payment{}
		var paidAt sql.NullTime
		var providerID, desc sql.NullString
		if err := rows.Scan(&p.ID, &p.TenantID, &p.Amount, &p.Currency, &p.Status, &p.Provider, &providerID, &desc, &p.CreatedAt, &paidAt); err != nil {
			return nil, err
		}
		if providerID.Valid {
			p.ProviderPaymentID = providerID.String
		}
		if desc.Valid {
			p.Description = desc.String
		}
		if paidAt.Valid {
			t := paidAt.Time
			p.PaidAt = &t
		}
		result = append(result, p)
	}
	return result, nil
}

// ListPaymentsPage returns a page of payments for a tenant plus the total count.
func (db *DB) ListPaymentsPage(tenantID string, page, pageSize int) ([]*Payment, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM payments WHERE tenant_id = ?`, tenantID).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.Query(
		`SELECT id, tenant_id, amount, currency, status, provider, provider_payment_id, description, created_at, paid_at FROM payments WHERE tenant_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		tenantID, pageSize, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*Payment
	for rows.Next() {
		p := &Payment{}
		var paidAt sql.NullTime
		var providerID, desc sql.NullString
		if err := rows.Scan(&p.ID, &p.TenantID, &p.Amount, &p.Currency, &p.Status, &p.Provider, &providerID, &desc, &p.CreatedAt, &paidAt); err != nil {
			return nil, 0, err
		}
		if providerID.Valid {
			p.ProviderPaymentID = providerID.String
		}
		if desc.Valid {
			p.Description = desc.String
		}
		if paidAt.Valid {
			t := paidAt.Time
			p.PaidAt = &t
		}
		result = append(result, p)
	}
	return result, total, nil
}

func getProvider(name string) PaymentProvider {
	switch name {
	case ProviderAlipay:
		return MockProvider{} // placeholder: replace with real Alipay integration
	case ProviderWechat:
		return MockProvider{} // placeholder: replace with real WeChat Pay integration
	case ProviderStripe:
		return MockProvider{} // placeholder: replace with real Stripe integration
	default:
		return MockProvider{}
	}
}
