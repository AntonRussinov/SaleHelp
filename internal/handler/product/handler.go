package product

import (
	"context"
	"net/http"
	"salehelp/domain"
	auth_google_handler "salehelp/internal/handler/auth_google"
	"strconv"

	"github.com/labstack/echo/v4"
)

type (
	Presenter interface {
		// Product(products *domain.Products) *view.ProductView
	}

	Service interface {
		GetAllProducts(ctx context.Context, merchantID string) ([]*domain.Product, error)
		//GetAllProducts(ctx context.Context, merchantID string) (*domain.Products, error)
	}

	// ShopGetter нужен для проверки, что магазин принадлежит пользователю.
	ShopGetter interface {
		GetByID(ctx context.Context, id int) (*domain.Shop, error)
	}

	Handler struct {
		service    Service
		presenter  Presenter
		shopGetter ShopGetter
	}
)

func NewHandler(service Service, presenter Presenter, shopGetter ShopGetter) *Handler {
	return &Handler{
		service:    service,
		presenter:  presenter,
		shopGetter: shopGetter,
	}
}

// ensureShopAccess проверяет JWT и что пользователь — владелец магазина (query-параметр "id"). Возвращает id магазина.
func (hand *Handler) ensureShopAccess(c echo.Context) (string, error) {
	userID := auth_google_handler.UserIDFromContext(c.Request().Context())
	if userID == 0 {
		return "", echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id, err := hand.getIDFromParam(c)
	if err != nil {
		return "", err
	}

	shopID, err := strconv.Atoi(id)
	if err != nil || shopID <= 0 {
		return "", echo.NewHTTPError(http.StatusBadRequest, "invalid shop ID")
	}

	shop, err := hand.shopGetter.GetByID(c.Request().Context(), shopID)
	if err != nil {
		return "", err
	}

	if shop == nil || shop.UserID != userID {
		return "", echo.NewHTTPError(http.StatusForbidden, "access denied")
	}

	return id, nil
}

func (*Handler) getIDFromParam(c echo.Context) (string, error) {
	// id магазина/мерчанта из query (см. @Param в Swagger)
	id := c.QueryParam("id")
	if id == "" {
		return "", echo.ErrBadRequest
	}
	return id, nil
}
