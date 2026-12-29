package di_test

import (
	"net/http"
	"net/http/httptest"
	"salehelp/internal/app/di"
	"salehelp/internal/config"
	"salehelp/internal/services/auth_google"
	"salehelp/pkg/logger/handlers/slogdiscard"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitRouter(t *testing.T) {
	t.Parallel()

	prov := di.NewProvider(slogdiscard.NewDiscardLogger(), &config.ServiceConfig{})
	err := prov.InitHandlers()
	require.NoError(t, err)
	prov.InitRouter()

	require.NotNil(t, prov.Router)
}

func TestProductsRouteRequiresJWT(t *testing.T) {
	t.Parallel()

	log := slogdiscard.NewDiscardLogger()
	prov := di.NewProvider(log, &config.ServiceConfig{Environment: "production"})

	authService, err := auth_google.NewService(log, nil, nil, nil, "", "test-secret", time.Hour)
	require.NoError(t, err)

	prov.Services.AuthGoogle = authService

	require.NoError(t, prov.InitHandlers())
	prov.InitRouter()

	rec := httptest.NewRecorder()
	prov.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products?id=1", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
