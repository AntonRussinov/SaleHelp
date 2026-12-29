package product_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"salehelp/domain"
	auth_google_handler "salehelp/internal/handler/auth_google"
	"salehelp/internal/handler/product"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type (
	stubService struct{ calledWith string }

	stubShopGetter struct{ err error }
)

const (
	testOwnerID = 7
	testShopID  = 1
)

func (s *stubService) GetAllProducts(_ context.Context, merchantID string) ([]*domain.Product, error) {
	s.calledWith = merchantID

	return []*domain.Product{{ID: 10, ShopID: testShopID}}, nil
}

func (s stubShopGetter) GetByID(_ context.Context, id int) (*domain.Shop, error) {
	if s.err != nil {
		return nil, s.err
	}

	if id != testShopID {
		return nil, nil //nolint:nilnil // repository contract: nil shop means "not found"
	}

	return &domain.Shop{ID: testShopID, UserID: testOwnerID}, nil
}

func TestGetProductByMerchantIDAccess(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name     string
		userID   int
		query    string
		wantCode int
	}{
		{name: "owner", userID: testOwnerID, query: "?id=1", wantCode: http.StatusOK},
		{name: "no user", userID: 0, query: "?id=1", wantCode: http.StatusUnauthorized},
		{name: "another user's shop", userID: 8, query: "?id=1", wantCode: http.StatusForbidden},
		{name: "unknown shop", userID: testOwnerID, query: "?id=2", wantCode: http.StatusForbidden},
		{name: "missing id", userID: testOwnerID, query: "", wantCode: http.StatusBadRequest},
		{name: "invalid id", userID: testOwnerID, query: "?id=abc", wantCode: http.StatusBadRequest},
	}

	for _, tt := range testcases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &stubService{}
			handler := product.NewHandler(service, nil, stubShopGetter{})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/products"+tt.query, nil)
			req = req.WithContext(auth_google_handler.SetUserIDToContext(req.Context(), tt.userID))
			rec := httptest.NewRecorder()

			err := handler.GetProductByMerchantID(echo.New().NewContext(req, rec))

			if tt.wantCode == http.StatusOK {
				require.NoError(t, err)
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, "1", service.calledWith)

				return
			}

			var httpErr *echo.HTTPError
			require.ErrorAs(t, err, &httpErr)
			assert.Equal(t, tt.wantCode, httpErr.Code)
			assert.Empty(t, service.calledWith)
		})
	}
}

func TestGetProductByMerchantIDShopError(t *testing.T) {
	t.Parallel()

	service := &stubService{}
	handler := product.NewHandler(service, nil, stubShopGetter{err: assert.AnError})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/products?id=1", nil)
	req = req.WithContext(auth_google_handler.SetUserIDToContext(req.Context(), testOwnerID))

	err := handler.GetProductByMerchantID(echo.New().NewContext(req, httptest.NewRecorder()))
	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, service.calledWith)
}
