package api

import (
	"fmt"
	"net/http"

	"github.com/nongpal/Palge-Backend/internal/account"
	"github.com/nongpal/Palge-Backend/internal/apperr"
	"github.com/nongpal/Palge-Backend/internal/audit"
	"github.com/nongpal/Palge-Backend/internal/domain"
	"github.com/nongpal/Palge-Backend/internal/usecase"
	"github.com/nongpal/Palge-Backend/internal/validator"
)

type AccountHandler struct {
	uc usecase.AccountUsecase
}

type AccountResponse struct {
	ID      int64 `json:"id"`
	UserID  int64 `json:"user_id"`
	Balance int64 `json:"balance"`
	// Status  string `json:"status"` // ini perlu diekspos? kalau iya, kapan?
}

func toAccountResp(acc *domain.Account) AccountResponse {
	return AccountResponse{
		ID:      acc.ID,
		UserID:  acc.UserID,
		Balance: acc.Balance,
	}
}

func toAccountResponses(accounts []*domain.Account) []AccountResponse {
	resps := make([]AccountResponse, 0, len(accounts))
	for _, a := range accounts {
		resps = append(resps, toAccountResp(a))
	}

	return resps
}

func (app *Application) createAccountHandler(w http.ResponseWriter, r *http.Request) {
	actorID := app.contextGetUser(r).ID

	newAccount, err := app.accountUC.Create(r.Context(), actorID)
	if err != nil {
		app.writeError(w, r, err)
		return
	}

	resp := toAccountResp(newAccount)
	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/accounts/%d", newAccount.ID))

	err = app.writeJSON(w, http.StatusCreated, envelope{"account": resp}, headers)

	if err != nil {
		app.writeError(w, r, err)
	}
}

func (app *Application) listAccountHandler(w http.ResponseWriter, r *http.Request) {
	actorID := app.contextGetUser(r).ID
	accounts, err := app.accountUC.List(r.Context(), actorID)
	if err != nil {
		app.writeError(w, r, err)
		return
	}

	resp := toAccountResponses(accounts)
	err = app.writeJSON(w, http.StatusOK, envelope{
		"account": resp,
	}, nil)

	if err != nil {
		app.writeError(w, r, err)
	}
}

func (app *Application) showAccountHandler(w http.ResponseWriter, r *http.Request) {
	accountID, err := app.readIDParam(r)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	actorID := app.contextGetUser(r).ID
	account, err := app.accountUC.Get(r.Context(), accountID, actorID)
	if err != nil {
		app.writeError(w, r, err)
		return
	}

	resp := toAccountResp(account)
	err = app.writeJSON(w, http.StatusOK, envelope{"account": resp}, nil)
	if err != nil {
		app.writeError(w, r, err)
	}
}

// START
// THESE `MoneyFunds` handler responsibility
func (app *Application) depositHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Amount int64 `json:"amount"`
	}

	id, err := app.readIDParam(r)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	err = app.readJSON(w, r, &input)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	v := validator.New()
	account.ValidateAmount(v, input.Amount)

	if !v.Valid() {
		app.writeError(w, r, apperr.WithFields(apperr.CodeValidationFailed, v.Errors))
		return
	}

	user := app.contextGetUser(r)

	account, err := app.transaction.Deposit(
		r.Context(),
		id,
		user.ID,
		input.Amount,
	)

	if err != nil {
		app.recordAuditLog(r, &audit.AuditLog{
			UserID:     &user.ID,
			Action:     "deposit",
			Resource:   "account",
			ResourceID: &id,
			Result:     "failed",
		})

		app.writeError(w, r, err)
		return
	}

	app.recordAuditLog(r, &audit.AuditLog{
		UserID:     &user.ID,
		Action:     "deposit",
		Resource:   "account",
		ResourceID: &id,
		Result:     "success",
	})

	err = app.writeJSON(
		w,
		http.StatusOK,
		envelope{"account": account},
		nil,
	)
	if err != nil {
		app.writeError(w, r, err)
	}
}

func (app *Application) withdrawHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Amount int64 `json:"amount"`
	}

	id, err := app.readIDParam(r)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	err = app.readJSON(w, r, &input)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	v := validator.New()
	if account.ValidateAmount(v, input.Amount); !v.Valid() {
		app.writeError(w, r, apperr.WithFields(apperr.CodeValidationFailed, v.Errors))
		return
	}

	user := app.contextGetUser(r)

	account, err := app.transaction.Withdraw(r.Context(), id, user.ID, input.Amount)
	if err != nil {
		app.recordAuditLog(r, &audit.AuditLog{
			UserID:     &user.ID,
			Action:     "withdraw",
			Resource:   "account",
			ResourceID: &id,
			Result:     "failed",
		})

		app.writeError(w, r, err)
		return
	}

	app.recordAuditLog(r, &audit.AuditLog{
		UserID:     &user.ID,
		Action:     "withdraw",
		Resource:   "account",
		ResourceID: &id,
		Result:     "success",
	})

	err = app.writeJSON(w, http.StatusOK, envelope{"account": account}, nil)
	if err != nil {
		app.writeError(w, r, err)
	}
}

func (app *Application) transferHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		From   int64 `json:"from"`
		To     int64 `json:"to"`
		Amount int64 `json:"amount"`
	}

	err := app.readJSON(w, r, &input)
	if err != nil {
		app.writeError(w, r, apperr.Wrap(apperr.CodeInvalidRequest, err))
		return
	}

	// bussiness logic (START)
	// validate soucre and destiny accounts
	// validate the amount
	v := validator.New()
	account.ValidateAmount(v, input.Amount)
	v.Check(input.From > 0, "from", "must be a valid account ID")
	v.Check(input.To > 0, "to", "must be a valid account ID")
	v.Check(input.From != input.To, "to", "cannot transfer to the same account")

	if !v.Valid() {
		app.writeError(w, r, apperr.WithFields(apperr.CodeValidationFailed, v.Errors))
		return
	}
	// bussiness logic (END)

	user := app.contextGetUser(r)

	sender, receiver, err := app.transaction.Transfer(r.Context(), user.ID, input.From, input.To, input.Amount)
	if err != nil {
		app.recordAuditLog(r, &audit.AuditLog{
			UserID:     &user.ID,
			Action:     "transfer",
			Resource:   "account",
			ResourceID: &input.From,
			Result:     "failed",
		})

		app.writeError(w, r, err)
		return
	}

	app.recordAuditLog(r, &audit.AuditLog{
		UserID:     &user.ID,
		Action:     "transfer",
		Resource:   "account",
		ResourceID: &input.From,
		Result:     "success",
	})

	err = app.writeJSON(w, http.StatusOK, envelope{
		"transfer": map[string]*account.Account{
			"from": sender,
			"to":   receiver,
		},
	}, nil)

	if err != nil {
		app.writeError(w, r, err)
	}
}
// END