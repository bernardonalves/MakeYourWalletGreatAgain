package ledger

import (
	"context"

	"mwga/internal/db/gen"
)

// Person is someone a transaction can be for ("who"), such as Eu, Namorada or Ambos.
type Person struct {
	ID               string
	Name             string
	TransactionCount int64
}

// People lists them in the order they were added.
func (l *Ledger) People(ctx context.Context) ([]Person, error) {
	rows, err := l.q().ListPeople(ctx)
	out := make([]Person, len(rows))
	for i, r := range rows {
		out[i] = Person{ID: r.ID, Name: r.Name, TransactionCount: r.TransactionCount}
	}
	return out, err
}

func (l *Ledger) CreatePerson(ctx context.Context, name string) (string, error) {
	name, err := cleanName("name", name)
	if err != nil {
		return "", err
	}
	id := NewID()
	err = l.q().CreatePerson(ctx, gen.CreatePersonParams{ID: id, Name: name, SortOrder: l.sortOrder()})
	if isUniqueViolation(err) {
		return "", invalid("name", "%q is already on the list", name)
	}
	return id, err
}

func (l *Ledger) RenamePerson(ctx context.Context, id, name string) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.q().GetPerson(ctx, id); err != nil {
		return notFound(err)
	}
	err = l.q().RenamePerson(ctx, gen.RenamePersonParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "%q is already on the list", name)
	}
	return err
}

// DeletePerson removes someone no transaction is for; otherwise rename them.
func (l *Ledger) DeletePerson(ctx context.Context, id string) error {
	p, err := l.q().GetPerson(ctx, id)
	if err != nil {
		return notFound(err)
	}
	n, err := l.q().CountTransactionsForPerson(ctx, nullString(id))
	if err != nil {
		return err
	}
	if n > 0 {
		return invalid("person", "%q is used by %d transactions; rename them instead", p.Name, n)
	}
	return l.q().DeletePerson(ctx, id)
}
