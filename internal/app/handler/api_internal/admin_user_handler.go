package api_internal

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
	"github.com/chunisupport/chunisupport-api/internal/domain/constants"
	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
	internaldto "github.com/chunisupport/chunisupport-api/internal/dto/api_internal"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/labstack/echo/v5"
)

// AdminUserHandler はADMIN専用のユーザー関連HTTPリクエストを処理します。
type AdminUserHandler struct {
	userUsecase usecase.UserUsecase
}

// NewAdminUserHandler は新しいAdminUserHandlerを生成します。
func NewAdminUserHandler(userUsecase usecase.UserUsecase) *AdminUserHandler {
	return &AdminUserHandler{userUsecase: userUsecase}
}

// GetAllUsers は GET /internal/users/ のユーザー一覧を返します。
// ADMIN専用で、プライベート・削除済み・プレイヤー未紐付けアカウントを含むすべてのユーザーを返します。
func (h *AdminUserHandler) GetAllUsers(c *echo.Context) error {
	query, err := url.ParseQuery(c.Request().URL.RawQuery)
	if err != nil {
		return apierror.ErrValidationFailed.WithInternal(err)
	}

	pageParam := query.Get("page")
	page := 1
	if pageParam != "" {
		p, err := strconv.Atoi(pageParam)
		if err != nil {
			// 正の桁あふれだけ422にし、非数値・空白・負の桁あふれは従来どおり1に補正する。
			// Atoiは桁あふれ時に最大・最小値へ飽和するため、p>0で正の巨大値だけを区別する。
			if p > 0 && errors.Is(err, strconv.ErrRange) {
				return apierror.ErrValidationFailed.WithInternal(fmt.Errorf("pageがintに収まりません: %w", err))
			}
		} else if p > 0 {
			page = p
		}
	}

	filter := repository.AdminUserFilter{Name: query.Get("name")}
	filter.IsSuspicious, err = adminUserBoolFilter(query, "is_suspicious")
	if err != nil {
		return apierror.ErrValidationFailed.WithInternal(err)
	}
	filter.IsPrivate, err = adminUserBoolFilter(query, "is_private")
	if err != nil {
		return apierror.ErrValidationFailed.WithInternal(err)
	}
	if query.Has("account_type") {
		accountTypeID, ok := constants.AccountTypeIDByName(query.Get("account_type"))
		if !ok {
			return apierror.ErrValidationFailed.WithInternal(errors.New("account_typeが無効です"))
		}
		filter.AccountTypeID = &accountTypeID
	}

	users, err := h.userUsecase.GetAllUsersForAdmin(c.Request().Context(), page, info.DefaultUserListLimit, filter)
	if err != nil {
		return apierror.FromUsecaseError(err)
	}

	result := make([]internaldto.AdminUserListResponse, 0, len(users))
	for _, user := range users {
		result = append(result, internaldto.AdminUserListResponse{UserName: user.UserName, AccountType: user.AccountType, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt, PlayerName: user.PlayerName, Rating: user.Rating, OverPowerValue: user.OverPowerValue, IsSuspicious: user.IsSuspicious, IsPrivate: user.IsPrivate})
	}
	return c.JSON(http.StatusOK, result)
}

func adminUserBoolFilter(query url.Values, name string) (*bool, error) {
	if !query.Has(name) {
		return nil, nil
	}
	switch query.Get(name) {
	case "true":
		return new(true), nil
	case "false":
		return new(false), nil
	default:
		return nil, fmt.Errorf("%sにはtrueまたはfalseを指定してください", name)
	}
}
