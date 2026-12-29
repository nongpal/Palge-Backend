package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/domain"
)

var fakeInternalDBError error = errors.New("fake internal DB error (500)")

type fakeAccountRepo struct {
	// Record input value
	createInput *domain.Account
	getID       int64
	getUserID   int64
	listUserID  int64

	createCount int
	getCount    int
	listCount   int

	// Configured return value
	createErr error
	getAcc    *domain.Account
	getErr    error
	listAcc   []*domain.Account
	listErr   error
}

func (f *fakeAccountRepo) Create(ctx context.Context, account *domain.Account) error {
	f.createCount++
	f.createInput = account
	return f.createErr
}

func (f *fakeAccountRepo) GetByIDForUser(ctx context.Context, id, userID int64) (*domain.Account, error) {
	f.getCount++
	f.getID = id
	f.getUserID = userID

	return f.getAcc, f.getErr
}

func (f *fakeAccountRepo) ListByUserID(ctx context.Context, userID int64) ([]*domain.Account, error) {
	f.listCount++
	f.listUserID = userID
	return f.listAcc, f.listErr
}

func (f *fakeAccountRepo) UpdateBalance(ctx context.Context, accountID, userID int64, amount int64) (*domain.Account, error) {
	return nil, nil
}

func assertEqual[T comparable](t *testing.T, want T, got T) {
	t.Helper()
	if got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func assertErr(t *testing.T, want, got error) {
	t.Helper()
	if want == nil && got != nil {
		t.Errorf("expect no error")
	}

	if want != nil && !errors.Is(got, want) {
		t.Errorf("expect error = %v, got %v", want, got)
	}
}

func requireNotNil[T any](t *testing.T, v *T) {
	t.Helper()
	if v == nil {
		t.Fatal("value is nil")
	}
}

func TestAccountUsecase(t *testing.T) {
	// NewAccountUsecase()
	t.Run("panic in account usecase constructor when port accountrepo is nil", onPanicNilAccountUsecase)
	t.Run("no panic when account usecase constructor not nil", noPanicNotNilAccountUsecase)

	// usecase.Create()
	t.Run("account creation", validAccountCreation)
	t.Run("simply simulate internal error from DB", createWithInternalError)

	// usecase.Get()
	t.Run("account get", validAccountGet)
	t.Run("get account by ID that ID does not exist", nonExistenAccountID)
	t.Run("paranoid testing that will be failed if the input args are swapped", paranoidGetArgsTest)
	t.Run("simulate internal errov from DB", getWithInternalError)
	t.Run("user1 read user2's account that does not belong to user1", ownershipNotFound)

	// usecase.Show()
	t.Run("account list", validAccountListing)
	t.Run("returns a zero list of a user's accounts if user doesn't have any account", zeroReturnedShowValue)
}

func onPanicNilAccountUsecase(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Errorf("Account Usecase constructor should be panic")
		}
	}()

	_ = NewAccountUsecase(nil)
}

func noPanicNotNilAccountUsecase(t *testing.T) {
	defer func() {
		r := recover()
		if r != nil {
			t.Errorf("Account Usecase constructor should not be panic")
		}
	}()

	repo := &fakeAccountRepo{}
	_ = NewAccountUsecase(repo)
}

func validAccountCreation(t *testing.T) {
	var uID int64 = 1
	ctx := context.Background()
	repo := &fakeAccountRepo{}
	uc := NewAccountUsecase(repo)

	acc, err := uc.Create(ctx, uID)
	requireNotNil(t, acc)
	assertErr(t, repo.createErr, err)
	assertEqual(t, uID, acc.UserID)
	assertEqual(t, 0, acc.Balance)
	assertEqual(t, domain.StatusActive, acc.Status)

	assertEqual(t, 1, repo.createCount)
	assertEqual(t, acc, repo.createInput)
}

func createWithInternalError(t *testing.T) {
	ctx := context.Background()
	repo := &fakeAccountRepo{
		createErr: fakeInternalDBError,
	}
	uc := NewAccountUsecase(repo)

	acc, err := uc.Create(ctx, 42)
	assertErr(t, fakeInternalDBError, err)
	assertEqual(t, nil, acc)
	assertEqual(t, 1, repo.createCount)
}

func validAccountGet(t *testing.T) {
	want := &domain.Account{
		ID:     10,
		UserID: 1,
		Status: domain.StatusActive,
	}
	repo := &fakeAccountRepo{getAcc: want}

	ctx := context.Background()
	uc := NewAccountUsecase(repo)

	acc, err := uc.Get(ctx, want.ID, want.UserID)
	assertErr(t, repo.getErr, err)
	assertEqual(t, want.UserID, acc.UserID)
	assertEqual(t, want.ID, acc.ID)
	assertEqual(t, want.Balance, acc.Balance)
	assertEqual(t, want.Status, acc.Status)

	assertEqual(t, 1, repo.getCount)
	assertEqual(t, want.ID, repo.getID)
	assertEqual(t, want.UserID, repo.getUserID)
}

func nonExistenAccountID(t *testing.T) {
	ctx := context.Background()
	want := &domain.Account{
		ID:     10,
		UserID: 1,
		Status: domain.StatusActive,
	}

	repo := &fakeAccountRepo{
		getAcc: want,
		getErr: apperr.New(apperr.CodeRecordNotFound),
	}
	uc := NewAccountUsecase(repo)

	got, err := uc.Get(ctx, 999, 1)
	assertErr(t, repo.getErr, err)
	assertEqual(t, nil, got)
	assertEqual(t, 999, repo.getID)
	assertEqual(t, 1, repo.getUserID)
}

func paranoidGetArgsTest(t *testing.T) {
	ctx := context.Background()
	want := &domain.Account{
		ID:     42,
		UserID: 9,
		Status: domain.StatusActive,
	}
	repo := &fakeAccountRepo{getAcc: want}
	uc := NewAccountUsecase(repo)

	_, _ = uc.Get(ctx, 42, 9)
	assertEqual(t, want.ID, repo.getID)
	assertEqual(t, want.UserID, repo.getUserID)

}

func getWithInternalError(t *testing.T) {
	ctx := context.Background()
	repo := &fakeAccountRepo{
		getErr: fakeInternalDBError,
	}

	uc := NewAccountUsecase(repo)
	got, err := uc.Get(ctx, 1, 1)
	assertErr(t, fakeInternalDBError, err)
	assertEqual(t, nil, got)
	assertEqual(t, 1, repo.getID)
	assertEqual(t, 1, repo.getUserID)
	assertEqual(t, 1, repo.getCount)
}

func ownershipNotFound(t *testing.T) {
	otherUser := int64(1)
	exactUser := int64(2)
	exactAccount := int64(9)

	ctx := context.Background()
	repo := &fakeAccountRepo{
		getAcc: &domain.Account{
			ID:     exactAccount,
			UserID: exactUser,
			Status: domain.StatusActive,
		},
		getErr: apperr.New(apperr.CodeRecordNotFound),
	}
	uc := NewAccountUsecase(repo)

	got, err := uc.Get(ctx, exactAccount, otherUser)
	assertErr(t, repo.getErr, err)
	assertEqual(t, nil, got)
	assertEqual(t, exactAccount, repo.getID)
	assertEqual(t, otherUser, repo.getUserID)
	assertEqual(t, 1, repo.getCount)
}

func validAccountListing(t *testing.T) {
	ctx := context.Background()
	IDs := []int64{1, 2}
	want := []*domain.Account{
		// first account
		{
			ID:     IDs[0],
			UserID: 1,
			Status: domain.StatusActive,
		},

		// second account
		{
			ID:     IDs[1],
			UserID: 1,
			Status: domain.StatusActive,
		},
	}

	repo := &fakeAccountRepo{
		listAcc: want,
	}

	uc := NewAccountUsecase(repo)

	got, err := uc.List(ctx, 1)
	assertErr(t, repo.listErr, err)
	assertEqual(t, len(want), len(got))

	for i, _ := range IDs {
		assertEqual(t, want[i].UserID, got[i].UserID)
		assertEqual(t, want[i].ID, got[i].ID)
		assertEqual(t, want[i].Balance, got[i].Balance)
		assertEqual(t, want[i].Status, got[i].Status)
		assertEqual(t, want[i].UserID, repo.listUserID)
	}

	assertEqual(t, 1, repo.listCount)
}

func zeroReturnedShowValue(t *testing.T) {
	ctx := context.Background()
	var want []*domain.Account

	repo := &fakeAccountRepo{listAcc: want}
	uc := NewAccountUsecase(repo)

	got, err := uc.List(ctx, 99) // assume user id with id: `1` is exist :D
	assertErr(t, nil, err)
	assertEqual(t, 1, repo.listCount)
	assertEqual(t, 99, repo.listUserID)
	assertEqual(t, 0, len(got))
	if !slices.Equal(got, want) {
		t.Errorf("expected want = %v, got %v", want, got)
	}
}
