package handler

import (
	"errors"
	"net/http"
	"strconv"

	"bankapi/internal/middleware"
	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/service"

	"github.com/gorilla/mux"
)

// AccountHandler обрабатывает защищённые эндпоинты работы со счетами.
type AccountHandler struct {
	accounts *service.AccountService
}

// NewAccountHandler создаёт handler поверх сервиса счетов.
func NewAccountHandler(accounts *service.AccountService) *AccountHandler {
	return &AccountHandler{accounts: accounts}
}

// Create — POST /accounts: создать новый счёт текущего пользователя.
func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	account, err := h.accounts.Create(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось создать счёт")
		return
	}
	writeJSON(w, http.StatusCreated, account)
}

// List — GET /accounts: список счетов текущего пользователя.
func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	accounts, err := h.accounts.List(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось получить счета")
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

// GetOne — GET /accounts/{id}: один счёт текущего пользователя.
func (h *AccountHandler) GetOne(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	accountID, err := idFromPath(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id счёта")
		return
	}

	account, err := h.accounts.Get(userID, accountID)
	if err != nil {
		writeBalanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

// Transfer — POST /transfer: перевод средств между счетами.
func (h *AccountHandler) Transfer(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	var req models.TransferRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.accounts.Transfer(userID, req.FromAccountID, req.ToAccountID, req.Amount); err != nil {
		writeBalanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "перевод выполнен"})
}

// History — GET /accounts/{id}/transactions: история операций по счёту.
func (h *AccountHandler) History(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	accountID, err := idFromPath(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id счёта")
		return
	}

	txs, err := h.accounts.History(userID, accountID)
	if err != nil {
		writeBalanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, txs)
}

// Deposit — POST /accounts/{id}/deposit: пополнение счёта.
func (h *AccountHandler) Deposit(w http.ResponseWriter, r *http.Request) {
	h.changeBalance(w, r, h.accounts.Deposit)
}

// Withdraw — POST /accounts/{id}/withdraw: списание со счёта.
func (h *AccountHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	h.changeBalance(w, r, h.accounts.Withdraw)
}

// changeBalance — общая часть deposit/withdraw: они отличаются только тем,
// какой метод сервиса вызвать. Передаём его как аргумент op.
func (h *AccountHandler) changeBalance(
	w http.ResponseWriter,
	r *http.Request,
	op func(userID, accountID int64, amount float64) (*models.Account, error),
) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	accountID, err := idFromPath(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id счёта")
		return
	}

	var req models.AmountRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	account, err := op(userID, accountID, req.Amount)
	if err != nil {
		writeBalanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

// writeBalanceError переводит доменные ошибки операций со счётом в HTTP-статусы.
func writeBalanceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "счёт не найден")
	case errors.Is(err, service.ErrForbidden):
		writeError(w, http.StatusForbidden, "счёт принадлежит другому пользователю")
	case errors.Is(err, repository.ErrInsufficientFunds):
		writeError(w, http.StatusUnprocessableEntity, "недостаточно средств")
	default:
		writeError(w, http.StatusInternalServerError, "операция не выполнена")
	}
}

// idFromPath извлекает числовой параметр пути по имени (например, {id}).
func idFromPath(r *http.Request, name string) (int64, error) {
	raw := mux.Vars(r)[name]
	return strconv.ParseInt(raw, 10, 64)
}
