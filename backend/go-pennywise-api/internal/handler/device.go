package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type DeviceHandler struct {
	Service *service.PushNotificationService
}

func (h DeviceHandler) RegisterPushToken(c *gin.Context) {
	var body model.DevicePushTokenReq
	if bindJSON(c, &body) {
		token, err := h.Service.RegisterToken(c.Request.Context(), body)
		answer(c, http.StatusOK, token, err, http.StatusBadRequest)
	}
}

func (h DeviceHandler) UnregisterPushToken(c *gin.Context) {
	// token comes as a query param (DELETEs don't reliably carry bodies) with a
	// JSON body fallback
	body := model.DevicePushTokenReq{ExpoPushToken: c.Query("expoPushToken")}
	if body.ExpoPushToken == "" && !bindJSON(c, &body) {
		return
	}
	answer(c, http.StatusOK, nil, h.Service.UnregisterToken(c.Request.Context(), body), http.StatusBadRequest)
}
