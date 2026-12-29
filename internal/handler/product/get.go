package product

import (
	"net/http"
	"salehelp/internal/handler"

	"github.com/labstack/echo/v4"
)

// GetProductByMerchantID возвращает список товаров магазина (shop ID из query). Доступ только у владельца магазина (JWT).
//
// @Summary     Список товаров
// @Description Товары магазина по query-параметру id. Доступ только у владельца магазина. Для списка с пагинацией используйте GET /v1/shops/{shopId}/products.
// @Tags        products
// @Produce     json
// @Security    BearerAuth
// @Param       id query int true "ID магазина"
// @Success     200 {array} domain.Product
// @Failure     400 {object} api.HTTPError
// @Failure     401 {object} api.HTTPError
// @Failure     403 {object} api.HTTPError
// @Failure     500 {object} api.HTTPError
// @Router      /v1/products [get]
func (hand *Handler) GetProductByMerchantID(c echo.Context) error {
	const op = "handler.UserProduct.GetUserProductByUserID"

	id, err := hand.ensureShopAccess(c)
	if err != nil {
		return err
	}

	data, err := hand.service.GetAllProducts(c.Request().Context(), id)
	if err != nil {
		return handler.WrapError(op, err)
	}

	// return c.JSON(http.StatusOK, hand.presenter.Product(data))
	return c.JSON(http.StatusOK, data)
}
