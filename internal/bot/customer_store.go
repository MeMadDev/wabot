package bot

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/customer"
)

// PostgresStore implements customer.Store (W-E). Every method is workspace-scoped —
// a customer/address row is only ever read or written within the caller's workspace,
// which is the cross-store isolation guarantee.
var _ customer.Store = (*PostgresStore)(nil)

// CreateCustomer inserts a new buyer for a store. Returns customer.ErrEmailTaken if
// the email already exists in that workspace (checked first; the unique index is the
// hard backstop).
func (s *PostgresStore) CreateCustomer(workspaceID, email, name, phone, passwordHash string) (customer.Customer, error) {
	if _, err := s.CustomerByEmail(workspaceID, email); err == nil {
		return customer.Customer{}, customer.ErrEmailTaken
	} else if !errors.Is(err, customer.ErrNotFound) {
		return customer.Customer{}, err
	}
	c := customer.Customer{WorkspaceID: workspaceID, Email: customer.NormalizeEmail(email), Name: name, Phone: phone, PasswordHash: passwordHash}
	err := s.pool.QueryRow(context.Background(),
		`insert into customers (workspace_id, email, name, phone, password_hash)
		 values ($1,$2,$3,$4,$5) returning id::text`,
		workspaceID, c.Email, name, phone, passwordHash).Scan(&c.ID)
	if err != nil {
		return customer.Customer{}, err
	}
	return c, nil
}

const customerSelect = `select id::text, workspace_id::text, email, name, phone, password_hash from customers`

func scanCustomer(row pgx.Row) (customer.Customer, error) {
	var c customer.Customer
	if err := row.Scan(&c.ID, &c.WorkspaceID, &c.Email, &c.Name, &c.Phone, &c.PasswordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return customer.Customer{}, customer.ErrNotFound
		}
		return customer.Customer{}, err
	}
	return c, nil
}

// CustomerByEmail looks up a customer within a workspace (case-insensitive email).
func (s *PostgresStore) CustomerByEmail(workspaceID, email string) (customer.Customer, error) {
	row := s.pool.QueryRow(context.Background(),
		customerSelect+` where workspace_id=$1 and lower(email)=lower($2)`, workspaceID, customer.NormalizeEmail(email))
	return scanCustomer(row)
}

// CustomerByID looks up a customer by id WITHIN a workspace (so a token for store A
// can never resolve a customer in store B).
func (s *PostgresStore) CustomerByID(workspaceID, id string) (customer.Customer, error) {
	row := s.pool.QueryRow(context.Background(),
		customerSelect+` where id=$1 and workspace_id=$2`, id, workspaceID)
	return scanCustomer(row)
}

// UpdateCustomerProfile updates name/phone for a customer in a workspace.
func (s *PostgresStore) UpdateCustomerProfile(workspaceID, id, name, phone string) error {
	_, err := s.pool.Exec(context.Background(),
		`update customers set name=$3, phone=$4 where id=$1 and workspace_id=$2`, id, workspaceID, name, phone)
	return err
}

// ListAddresses returns a customer's saved addresses (workspace-scoped).
func (s *PostgresStore) ListAddresses(workspaceID, customerID string) ([]customer.Address, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, label, address, is_default from customer_addresses
		 where customer_id=$1 and workspace_id=$2 order by is_default desc, created_at asc`, customerID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []customer.Address
	for rows.Next() {
		var a customer.Address
		if err := rows.Scan(&a.ID, &a.Label, &a.Address, &a.IsDefault); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAddress saves a new address for a customer in a workspace.
func (s *PostgresStore) AddAddress(workspaceID, customerID, label, address string) (customer.Address, error) {
	var a customer.Address
	a.Label, a.Address = label, address
	err := s.pool.QueryRow(context.Background(),
		`insert into customer_addresses (customer_id, workspace_id, label, address)
		 values ($1,$2,$3,$4) returning id::text`, customerID, workspaceID, label, address).Scan(&a.ID)
	if err != nil {
		return customer.Address{}, err
	}
	return a, nil
}

// DeleteAddress removes an address owned by a customer in a workspace.
func (s *PostgresStore) DeleteAddress(workspaceID, customerID, addressID string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from customer_addresses where id=$1 and customer_id=$2 and workspace_id=$3`,
		addressID, customerID, workspaceID)
	return err
}

// ListOrdersByCustomer returns a customer's order history within their store.
func (s *PostgresStore) ListOrdersByCustomer(wsID, customerID string) ([]Order, error) {
	rows, err := s.pool.Query(context.Background(),
		orderSelect+` where workspace_id=$1 and customer_id=$2 order by created_at desc limit 100`, wsID, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
